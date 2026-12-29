package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

func TestCaseFollowUpIntegration(t *testing.T) {
	if os.Getenv("ASOS_CASE_FOLLOW_UP") != "1" {
		t.Skip("requires the isolated Compose API, PostGIS and Mailpit services")
	}
	f := newCaseTestFixture(t, true)
	t.Run("suggests only nearby recent public cases and allows a separate report", f.testDuplicateHints)
	t.Run("follows idempotently and removes only the caller's relation", f.testCaseFollow)
	t.Run("saves observations atomically without widening access", f.testCaseObservations)
	t.Run("replays one observation after a busy retry", f.testObservationBusyRetry)
}

func (f caseTestFixture) testDuplicateHints(t *testing.T) {
	reporter, access := f.reporter(t)
	otherReporter, otherAccess := f.reporter(t)
	center := geo.Point{Lat: -37.65, Lon: -144.75}
	remoteExact := geo.Point{Lat: center.Lat - 0.01, Lon: center.Lon}
	publish := func(animal string, age time.Duration, distanceM int, exact geo.Point, account, token string) string {
		body := f.publication(t)
		body.Animal = animal
		body.ObservedAt = time.Now().UTC().Add(-age).Truncate(time.Second)
		body.Location.Lat, body.Location.Lon = exact.Lat, exact.Lon
		published := f.assertPublished(t, f.createCase(body, token, newID(t)), account, body)
		f.exec(t, `
			UPDATE public.case_locations
			SET public_position = ST_Project(
			    ST_SetSRID(ST_MakePoint($2::float8, $3::float8), 4326)::geography, $4::float8, 0::float8)
			WHERE case_id = $1`, published.ID, center.Lon, center.Lat, float64(distanceM))
		return published.ID
	}
	match := publish("dog", time.Hour, 0, remoteExact, reporter, access)
	nearby := publish("dog", 23*time.Hour+55*time.Minute, 299, remoteExact, reporter, access)
	publish("dog", time.Hour, 301, center, reporter, access)
	publish("dog", 24*time.Hour+time.Minute, 0, center, reporter, access)
	restricted := publish("dog", time.Hour, 0, center, reporter, access)
	publish("cat", time.Hour, 0, center, otherReporter, otherAccess)
	f.exec(t, "UPDATE public.cases SET visibility = 'restricted' WHERE id = $1", restricted)
	search := func(point geo.Point) string {
		return fmt.Sprintf("/cases/possible-duplicates?animal_type=dog&near=%.6f,%.6f", point.Lon, point.Lat)
	}
	query := search(center)
	assertMatches := func(path string, expected ...string) *string {
		t.Helper()
		reply := f.api(http.MethodGet, path, nil, "", "")
		assertCaseNoStore(t, reply)
		page := decode[casePage[caseObject]](t, reply, http.StatusOK)
		if page.Items == nil || len(page.Items) != len(expected) {
			t.Fatalf("wanted %d duplicate hints, received %d", len(expected), len(page.Items))
		}
		for i, id := range expected {
			var point geo.Point
			if json.Unmarshal(page.Items[i]["approximate_point"], &point) != nil || point == (geo.Point{}) ||
				id == match && math.Hypot(point.Lon-center.Lon, point.Lat-center.Lat) > 1e-8 || point == remoteExact {
				t.Fatal("a duplicate hint did not contain the expected approximate point")
			}
			assertPublicCase(t, page.Items[i], id, &point)
		}
		return page.Next
	}
	next := assertMatches(query+"&limit=1", match)
	if next == nil {
		t.Fatal("duplicate hints lost the public-distance cursor")
	}
	cursor := "&cursor=" + url.QueryEscape(*next)
	if assertMatches(query+"&limit=1"+cursor, nearby) != nil {
		t.Fatal("duplicate hints returned an unexpected continuation")
	}
	assertMatches(search(remoteExact))
	for _, invalid := range []string{
		strings.Replace(query, "dog", "cat", 1) + cursor,
		search(remoteExact) + cursor,
		query + "&radius_m=400",
		"/cases/possible-duplicates?animal_type=dog",
	} {
		wantError(t, f.api(http.MethodGet, invalid, nil, "", ""), http.StatusBadRequest, "VALIDATION_FAILED")
	}
	wantError(t, f.api(http.MethodGet, query, nil, "invalid-token", ""), http.StatusUnauthorized, "AUTH_REQUIRED")

	f.exec(t, "UPDATE public.cases SET visibility = 'listed', status = 'accepted' WHERE id = $1", restricted)
	assertMatches(query, match, nearby)
	f.exec(t, "UPDATE public.cases SET status = 'open' WHERE id = $1", restricted)
	f.exec(t, "UPDATE public.case_locations SET public_position = NULL WHERE case_id = $1", restricted)
	assertMatches(query, match, nearby)
	f.exec(t, "UPDATE public.service_regions SET enabled = false WHERE id = $1", f.regionID)
	assertMatches(query)
	f.exec(t, "UPDATE public.service_regions SET enabled = true WHERE id = $1", f.regionID)

	body := f.publication(t)
	body.Location.Lat, body.Location.Lon = center.Lat, center.Lon
	separate := f.assertPublished(t, f.createCase(body, otherAccess, newID(t)), otherReporter, body)
	if separate.ID == match || separate.RelatedID != nil {
		t.Fatal("submitting a separate case merged or linked it to a possible match")
	}
	f.assertCaseCount(t, otherReporter, 2)
	f.assertFollowUpFacts(t, match, otherReporter, followUpFacts{})
}

func (f caseTestFixture) testCaseFollow(t *testing.T) {
	reporter, ownerAccess := f.reporter(t)
	follower, access := f.reporter(t)
	otherFollower, otherAccess := f.reporter(t)
	body := f.publication(t)
	published := f.assertPublished(t, f.createCase(body, ownerAccess, newID(t)), reporter, body)
	path := "/cases/" + published.ID + "/follow"
	key := newID(t)

	wantError(t, f.api(http.MethodPost, path, nil, "", key), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, f.api(http.MethodDelete, path, nil, "", ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	first, second := race(func() response { return f.api(http.MethodPost, path, nil, access, key) })
	assertFollowUpNoContent(t, first)
	assertFollowUpNoContent(t, second)
	assertFollowUpNoContent(t, f.api(http.MethodPost, path, nil, access, newID(t)))
	assertFollowUpNoContent(t, f.api(http.MethodPost, path, nil, otherAccess, newID(t)))
	f.assertFollowUpFacts(t, published.ID, follower, followUpFacts{Source: "direct"})
	f.assertFollowUpFacts(t, published.ID, otherFollower, followUpFacts{Source: "direct"})

	f.exec(t, "UPDATE public.cases SET visibility = 'hidden' WHERE id = $1", published.ID)
	wantError(t, f.api(http.MethodPost, path, nil, access, key), http.StatusNotFound, "NOT_FOUND")
	assertFollowUpNoContent(t, f.api(http.MethodDelete, path, nil, access, ""))
	assertFollowUpNoContent(t, f.api(http.MethodDelete, path, nil, access, ""))
	assertFollowUpNoContent(t, f.api(http.MethodDelete, "/cases/"+newID(t)+"/follow", nil, access, ""))
	f.assertFollowUpFacts(t, published.ID, follower, followUpFacts{})
	f.api(http.MethodPost, "/auth/logout", nil, otherAccess, "").want(t, http.StatusNoContent)
	wantError(t, f.api(http.MethodDelete, path, nil, otherAccess, ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	f.assertFollowUpFacts(t, published.ID, otherFollower, followUpFacts{Source: "direct"})
}

type witnessObservation struct {
	Observations []string  `json:"observations"`
	ObservedAt   time.Time `json:"observed_at"`
	PrivateNote  string    `json:"private_note"`
}

type witnessReceipt struct {
	ID        string    `json:"id"`
	CaseID    string    `json:"case_id"`
	CreatedAt time.Time `json:"created_at"`
}

func (f caseTestFixture) testCaseObservations(t *testing.T) {
	reporter, ownerAccess := f.reporter(t)
	witness, access := f.reporter(t)
	const witnessName = "DEMO witness display name"
	f.api(http.MethodPatch, "/me", map[string]string{"display_name": witnessName}, access, "").want(t, http.StatusOK)
	body := f.publication(t)
	published := f.assertPublished(t, f.createCase(body, ownerAccess, newID(t)), reporter, body)
	path := "/cases/" + published.ID
	command := witnessObservation{
		Observations: []string{"visible_injury"},
		ObservedAt:   time.Now().UTC().Add(-30 * time.Second).Truncate(time.Second),
		PrivateNote:  "DEMO private witness note",
	}
	key := newID(t)
	add := func(value witnessObservation, token, writeKey string) response {
		return f.api(http.MethodPost, path+"/observations", value, token, writeKey)
	}
	wantError(t, add(command, "", key), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, add(command, access, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	invalid := command
	invalid.Observations, invalid.PrivateNote = []string{}, " "
	wantError(t, add(invalid, access, key), http.StatusBadRequest, "VALIDATION_FAILED")
	invalid = command
	invalid.ObservedAt = time.Now().UTC().Add(6 * time.Minute)
	wantError(t, add(invalid, access, key), http.StatusBadRequest, "VALIDATION_FAILED")

	t.Run("replay record failure rolls back the observation, follow and private event", func(t *testing.T) {
		f.caseDDL(t, `
			CREATE FUNCTION public.demo_fail_observation_key() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF NEW.observation_id IS NOT NULL THEN
					RAISE EXCEPTION 'DEMO witness replay record failure';
				END IF;
				RETURN NEW;
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_observation_key()") })
		f.caseDDL(t, `
			CREATE TRIGGER demo_fail_observation_key BEFORE INSERT ON public.idempotency_records
			FOR EACH ROW EXECUTE FUNCTION public.demo_fail_observation_key()`)
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_observation_key ON public.idempotency_records") })
		wantError(t, add(command, access, key), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		f.assertFollowUpFacts(t, published.ID, witness, followUpFacts{})
	})

	f.discardObservationResponse(t, path+"/observations", command, access, key)
	first, second := race(func() response { return add(command, access, key) })
	receipt := assertWitnessReceipt(t, first, published.ID)
	if assertWitnessReceipt(t, second, published.ID) != receipt {
		t.Fatal("recovery after a lost response returned different observation receipts")
	}
	f.assertStoredWitnessObservation(t, receipt, witness, command)
	f.assertFollowUpFacts(t, published.ID, witness, followUpFacts{Source: "observation", Observations: 1, PrivateEvents: 1, ObservationKeys: 1})
	f.assertWitnessHistory(t, path, published, ownerAccess, access, witness, witnessName, command)

	assertFollowUpNoContent(t, f.api(http.MethodDelete, path+"/follow", nil, access, ""))
	if assertWitnessReceipt(t, add(command, access, key), published.ID) != receipt {
		t.Fatal("replaying a saved observation returned a different receipt")
	}
	f.assertFollowUpFacts(t, published.ID, witness, followUpFacts{Observations: 1, PrivateEvents: 1, ObservationKeys: 1})

	changed := command
	changed.PrivateNote = "DEMO competing private note"
	wantError(t, add(changed, access, key), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	competingKey := newID(t)
	var replies [2]response
	var group sync.WaitGroup
	start := make(chan struct{})
	commands := []witnessObservation{command, changed}
	for i, candidate := range commands {
		group.Go(func() {
			<-start
			replies[i] = add(candidate, access, competingKey)
		})
	}
	close(start)
	group.Wait()
	winner, loser := 0, 1
	if replies[1].status == http.StatusCreated {
		winner, loser = loser, winner
	}
	competingReceipt := assertWitnessReceipt(t, replies[winner], published.ID)
	wantError(t, replies[loser], http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	if competingReceipt.ID == receipt.ID {
		t.Fatal("the new observation key reused the old receipt")
	}
	f.assertStoredWitnessObservation(t, competingReceipt, witness, commands[winner])

	f.exec(t, "UPDATE public.cases SET status = 'accepted' WHERE id = $1", published.ID)
	wantError(t, add(changed, access, newID(t)), http.StatusConflict, "TRANSITION_NOT_ALLOWED")
	if assertWitnessReceipt(t, add(command, access, key), published.ID) != receipt {
		t.Fatal("accepting a case lost the receipt for an earlier observation")
	}
	f.exec(t, "UPDATE public.cases SET status = 'open', visibility = 'restricted' WHERE id = $1", published.ID)
	wantError(t, add(command, access, newID(t)), http.StatusNotFound, "NOT_FOUND")
	wantError(t, add(command, access, key), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "UPDATE public.cases SET visibility = 'listed' WHERE id = $1", published.ID)
	f.exec(t, "UPDATE public.service_regions SET enabled = false WHERE id = $1", f.regionID)
	wantError(t, add(command, access, key), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.api(http.MethodPost, path+"/follow", nil, access, newID(t)), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "UPDATE public.service_regions SET enabled = true WHERE id = $1", f.regionID)

	f.api(http.MethodPost, "/auth/logout", nil, access, "").want(t, http.StatusNoContent)
	wantError(t, add(command, access, key), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, add(command, access, newID(t)), http.StatusUnauthorized, "AUTH_REQUIRED")
	f.assertFollowUpFacts(t, published.ID, witness, followUpFacts{Source: "observation", Observations: 2, PrivateEvents: 2, ObservationKeys: 2})
}

func (f caseTestFixture) assertWitnessHistory(t *testing.T, path string, published publishedCase, ownerAccess, access, witness, witnessName string, command witnessObservation) {
	t.Helper()
	reporterReply := f.api(http.MethodGet, path+"/events", nil, ownerAccess, "")
	assertCaseNoStore(t, reporterReply)
	private := decode[casePage[caseObject]](t, reporterReply, http.StatusOK)
	if private.View != "private" || len(private.Items) != 2 || private.Next != nil {
		t.Fatal("reporter history did not include the private witness event")
	}
	assertEvent(t, private.Items[0], "created", true)
	event := private.Items[1]
	assertCaseFields(t, event, "id", "type", "created_at", "actor_label", "outcome", "observation")
	if caseString(event, "type") != "observations_added" || string(event["outcome"]) != "null" ||
		bytes.Contains(reporterReply.body, []byte(witnessName)) || bytes.Contains(reporterReply.body, []byte(witness)) {
		t.Fatal("reporter history returned an unexpected witness event or revealed the witness identity")
	}
	var eventObservation caseObject
	var observed witnessObservation
	if json.Unmarshal(event["observation"], &eventObservation) != nil ||
		json.Unmarshal(event["observation"], &observed) != nil || observed.PrivateNote != command.PrivateNote ||
		!observed.ObservedAt.Equal(command.ObservedAt) || !slices.Equal(observed.Observations, command.Observations) {
		t.Fatal("the private event did not return the saved observation")
	}
	assertCaseFields(t, eventObservation, "observations", "observed_at", "private_note")

	for _, token := range []string{"", access} {
		detail := f.api(http.MethodGet, path, nil, token, "")
		assertCaseNoStore(t, detail)
		assertPublicCase(t, decode[caseObject](t, detail, http.StatusOK), published.ID, published.PublicPoint)
		reply := f.api(http.MethodGet, path+"/events", nil, token, "")
		assertCaseNoStore(t, reply)
		history := decode[casePage[caseObject]](t, reply, http.StatusOK)
		if history.View != "safe" || len(history.Items) != 1 || history.Next != nil {
			t.Fatal("public history revealed a private observation")
		}
		assertEvent(t, history.Items[0], "created", false)
	}
}

func assertFollowUpNoContent(t *testing.T, r response) {
	t.Helper()
	r.want(t, http.StatusNoContent)
	assertCaseNoStore(t, r)
	if len(r.body) != 0 {
		t.Fatal("a follow request returned case data")
	}
}

func assertWitnessReceipt(t *testing.T, r response, caseID string) witnessReceipt {
	t.Helper()
	assertCaseNoStore(t, r)
	item := decode[caseObject](t, r, http.StatusCreated)
	assertCaseFields(t, item, "id", "case_id", "created_at")
	receipt := decode[witnessReceipt](t, r, http.StatusCreated)
	if receipt.ID == "" || receipt.CaseID != caseID || receipt.CreatedAt.IsZero() {
		t.Fatal("invalid observation receipt")
	}
	return receipt
}

func (f caseTestFixture) discardObservationResponse(t *testing.T, path string, command witnessObservation, access, key string) {
	t.Helper()
	data, err := json.Marshal(command)
	if err != nil {
		t.Fatal("could not encode the synthetic observation")
	}
	req, err := http.NewRequestWithContext(f.ctx, http.MethodPost, apiURL+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal("could not construct the observation request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Idempotency-Key", key)
	res, err := f.client.Do(req)
	if err != nil {
		t.Fatal("initial observation transport failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("initial observation returned HTTP %d", res.StatusCode)
	}
}

type followUpFacts struct {
	Source                                       string
	Observations, PrivateEvents, ObservationKeys int
}

func (f caseTestFixture) assertFollowUpFacts(t *testing.T, caseID, account string, want followUpFacts) {
	t.Helper()
	var got followUpFacts
	err := f.db.QueryRow(f.ctx, `
		SELECT COALESCE((SELECT source FROM public.case_follows WHERE case_id = $1 AND user_id = $2), ''),
		       (SELECT count(*) FROM public.case_observations WHERE case_id = $1),
		       (SELECT count(*) FROM public.case_events WHERE case_id = $1 AND type = 'observations_added'
		          AND visibility_class = 'participant' AND safe_payload = '{}'::jsonb),
		       (SELECT count(*) FROM public.idempotency_records WHERE case_id = $1 AND observation_id IS NOT NULL)
	`, caseID, account).Scan(&got.Source, &got.Observations, &got.PrivateEvents, &got.ObservationKeys)
	if err != nil {
		t.Fatal("could not read isolated case follow-up state")
	}
	if got != want {
		t.Fatalf("unexpected follow-up state: got %+v, want %+v", got, want)
	}
}

func (f caseTestFixture) assertStoredWitnessObservation(t *testing.T, receipt witnessReceipt, witness string, command witnessObservation) {
	t.Helper()
	var stored witnessObservation
	var created time.Time
	err := f.db.QueryRow(f.ctx, `
		SELECT o.observations, o.observed_at, o.private_note, o.created_at
		FROM public.case_observations o
		JOIN public.case_events e ON e.id = o.event_id AND e.case_id = o.case_id
		JOIN public.idempotency_records k ON k.observation_id = o.id AND k.case_id = o.case_id
		WHERE o.id = $1 AND o.case_id = $2 AND o.author_id = $3 AND k.account_id = o.author_id
		  AND e.type = 'observations_added' AND e.visibility_class = 'participant'
		  AND e.safe_payload = '{}'::jsonb
	`, receipt.ID, receipt.CaseID, witness).Scan(&stored.Observations, &stored.ObservedAt, &stored.PrivateNote, &created)
	if err != nil || !slices.Equal(stored.Observations, command.Observations) ||
		!stored.ObservedAt.Equal(command.ObservedAt) || stored.PrivateNote != command.PrivateNote || !created.Equal(receipt.CreatedAt) {
		t.Fatal("the observation receipt did not refer to the saved witness facts")
	}
}
