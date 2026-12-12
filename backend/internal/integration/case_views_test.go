package integration

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

type casePage[T any] struct {
	Scope string  `json:"scope"`
	View  string  `json:"view"`
	Items []T     `json:"items"`
	Next  *string `json:"next_cursor"`
}

type caseObject map[string]json.RawMessage

func TestCaseViewsIntegration(t *testing.T) {
	if os.Getenv("ASOS_CASE_VIEWS") != "1" {
		t.Skip("requires the isolated Compose API, PostGIS and Mailpit services")
	}
	f := newCaseTestFixture(t, true)
	t.Run("reads current public and reporter projections", f.testCaseViews)
	t.Run("filters and paginates by public spatial data", f.testCaseSpatialViews)
	t.Run("updates atomically and rechecks authorization on replay", f.testCaseUpdate)
	t.Run("keeps reporter contact private and requires a matching assignment", f.testCaseContactUpdate)
}

func (f caseTestFixture) testCaseViews(t *testing.T) {
	reporter, access := f.reporter(t)
	_, outsider := f.reporter(t)
	const displayName = "DEMO reporter"
	f.api(http.MethodPatch, "/me", map[string]string{"display_name": displayName}, access, "").want(t, http.StatusOK)
	body := f.publication(t)
	first := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	body.DraftID = newID(t)
	second := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	body.DraftID = newID(t)
	restricted := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	body.DraftID = newID(t)
	terminal := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	path := "/cases/" + first.ID
	list := "/cases?region_id=" + f.regionID
	mine := "/me/cases?scope=reported"
	f.exec(t, "UPDATE public.cases SET visibility = 'restricted' WHERE id = $1", restricted.ID)
	f.exec(t, `
		UPDATE public.cases SET status = 'completed', closed_at = statement_timestamp(), outcome = 'assistance_provided'
		WHERE id = $1`, terminal.ID)
	f.exec(t, "UPDATE public.cases SET updated_at = statement_timestamp() WHERE id IN ($1, $2, $3, $4)",
		first.ID, second.ID, restricted.ID, terminal.ID)
	f.exec(t, `
		INSERT INTO public.case_events (case_id, sequence, type, actor_id, visibility_class, safe_payload, created_at)
		VALUES ($1, 2, 'moderation_changed', $2, 'staff', jsonb_build_object('description', $3::text), statement_timestamp())`,
		first.ID, reporter, body.Description)

	targetOrder := []string{first.ID, second.ID}
	slices.Sort(targetOrder)
	slices.Reverse(targetOrder)
	public := decode[casePage[caseObject]](t, f.api(http.MethodGet, list+"&limit=1", nil, "", ""), http.StatusOK)
	if len(public.Items) != 1 || public.Next == nil {
		t.Fatal("first public page did not have one case and a continuation cursor")
	}
	assertPublicCase(t, public.Items[0], targetOrder[0], first.PublicPoint)
	tail := decode[casePage[caseObject]](t, f.api(http.MethodGet, list+"&cursor="+url.QueryEscape(*public.Next), nil, "", ""), http.StatusOK)
	if len(tail.Items) != 1 || tail.Next != nil {
		t.Fatal("public pagination did not exclude restricted or completed cases")
	}
	assertPublicCase(t, tail.Items[0], targetOrder[1], first.PublicPoint)
	wantError(t, f.api(http.MethodGet, list+"&animal_type=dog&cursor="+url.QueryEscape(*public.Next), nil, "", ""),
		http.StatusBadRequest, "VALIDATION_FAILED")

	for _, token := range []string{"", outsider} {
		reply := f.api(http.MethodGet, path, nil, token, "")
		assertCaseNoStore(t, reply)
		assertPublicCase(t, decode[caseObject](t, reply, http.StatusOK), first.ID, first.PublicPoint)
		historyReply := f.api(http.MethodGet, path+"/events", nil, token, "")
		assertCaseNoStore(t, historyReply)
		history := decode[casePage[caseObject]](t, historyReply, http.StatusOK)
		if history.View != "safe" || len(history.Items) != 1 || history.Next != nil {
			t.Fatal("public history did not return exactly the visible creation event")
		}
		assertEvent(t, history.Items[0], "created", false)
		for _, inaccessible := range []string{restricted.ID, terminal.ID, newID(t)} {
			wantError(t, f.api(http.MethodGet, "/cases/"+inaccessible, nil, token, ""), http.StatusNotFound, "NOT_FOUND")
			wantError(t, f.api(http.MethodGet, "/cases/"+inaccessible+"/events", nil, token, ""), http.StatusNotFound, "NOT_FOUND")
		}
	}
	for _, suffix := range []string{"", "/events"} {
		wantError(t, f.api(http.MethodGet, path+suffix, nil, "invalid-token", ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	}
	wantError(t, f.api(http.MethodGet, path+"?projection=private", nil, outsider, ""), http.StatusBadRequest, "VALIDATION_FAILED")

	ownerReply := f.api(http.MethodGet, path, nil, access, "")
	assertCaseNoStore(t, ownerReply)
	if !reflect.DeepEqual(decode[publishedCase](t, ownerReply, http.StatusOK), first) {
		t.Fatal("reporter detail diverged from the committed participant projection")
	}
	restrictedReply := decode[publishedCase](t, f.api(http.MethodGet, "/cases/"+restricted.ID, nil, access, ""), http.StatusOK)
	closedReply := decode[publishedCase](t, f.api(http.MethodGet, "/cases/"+terminal.ID, nil, access, ""), http.StatusOK)
	if restrictedReply.ReporterID != reporter || closedReply.Status != "completed" || closedReply.ReporterID != reporter {
		t.Fatal("the reporter lost access to their restricted or recently closed case")
	}
	ownerHistoryReply := f.api(http.MethodGet, path+"/events", nil, access, "")
	assertCaseNoStore(t, ownerHistoryReply)
	ownerHistory := decode[casePage[caseObject]](t, ownerHistoryReply, http.StatusOK)
	if ownerHistory.View != "private" || len(ownerHistory.Items) != 1 || ownerHistory.Next != nil {
		t.Fatal("reporter history did not filter staff-only events")
	}
	assertEvent(t, ownerHistory.Items[0], "created", true)
	if caseString(ownerHistory.Items[0], "actor_label") != displayName {
		t.Fatal("reporter history did not return their permitted display name")
	}

	wantError(t, f.api(http.MethodGet, mine, nil, "", ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, f.api(http.MethodGet, mine+"&reporter_id="+reporter, nil, access, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	reportedReply := f.api(http.MethodGet, mine+"&limit=1", nil, access, "")
	assertCaseNoStore(t, reportedReply)
	reported := decode[casePage[publishedCase]](t, reportedReply, http.StatusOK)
	orderedIDs := []string{first.ID, second.ID, restricted.ID, terminal.ID}
	slices.Sort(orderedIDs)
	slices.Reverse(orderedIDs)
	if reported.Scope != "reported" || len(reported.Items) != 1 || reported.Items[0].ID != orderedIDs[0] ||
		reported.Items[0].Location == nil || reported.Items[0].ReporterID != reporter || reported.Next == nil {
		t.Fatal("first reported page did not preserve the reporter projection and deterministic tie order")
	}
	rest := "&cursor=" + url.QueryEscape(*reported.Next)
	wantError(t, f.api(http.MethodGet, mine+rest, nil, outsider, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	wantError(t, f.api(http.MethodGet, "/me/cases?scope=accepted"+rest, nil, access, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	reportedTail := decode[casePage[publishedCase]](t, f.api(http.MethodGet, mine+rest, nil, access, ""), http.StatusOK)
	if reportedTail.Scope != "reported" || len(reportedTail.Items) != 3 || reportedTail.Next != nil {
		t.Fatal("reported pagination did not return the remaining reporter cases")
	}
	for i, item := range reportedTail.Items {
		if item.ID != orderedIDs[i+1] || item.ReporterID != reporter {
			t.Fatal("reported pagination skipped or repeated a case with a tied timestamp")
		}
	}
	otherReported := decode[casePage[publishedCase]](t, f.api(http.MethodGet, mine, nil, outsider, ""), http.StatusOK)
	if otherReported.Scope != "reported" || otherReported.Items == nil || len(otherReported.Items) != 0 {
		t.Fatal("another account received the reporter's cases")
	}
	accepted := decode[casePage[publishedCase]](t, f.api(http.MethodGet, "/me/cases?scope=accepted", nil, access, ""), http.StatusOK)
	if accepted.Scope != "accepted" || accepted.Items == nil || len(accepted.Items) != 0 || accepted.Next != nil {
		t.Fatal("the empty assignment scope was not a complete page")
	}
	f.exec(t, "UPDATE public.cases SET closed_at = statement_timestamp() - interval '91 days' WHERE id = $1", terminal.ID)
	wantError(t, f.api(http.MethodGet, "/cases/"+terminal.ID, nil, access, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.api(http.MethodGet, "/cases/"+terminal.ID+"/events", nil, access, ""), http.StatusNotFound, "NOT_FOUND")
	retained := decode[casePage[publishedCase]](t, f.api(http.MethodGet, mine, nil, access, ""), http.StatusOK)
	if len(retained.Items) != 3 || slices.ContainsFunc(retained.Items, func(item publishedCase) bool { return item.ID == terminal.ID }) {
		t.Fatal("the reporter list included a case beyond retention")
	}

	t.Run("disabling the region removes public visibility", func(t *testing.T) {
		f.exec(t, "UPDATE public.service_regions SET enabled = false WHERE id = $1", f.regionID)
		t.Cleanup(func() { f.exec(t, "UPDATE public.service_regions SET enabled = true WHERE id = $1", f.regionID) })
		wantError(t, f.api(http.MethodGet, path, nil, "", ""), http.StatusNotFound, "NOT_FOUND")
		wantError(t, f.api(http.MethodGet, path+"/events", nil, "", ""), http.StatusNotFound, "NOT_FOUND")
		page := decode[casePage[caseObject]](t, f.api(http.MethodGet, list, nil, "", ""), http.StatusOK)
		if len(page.Items) != 0 {
			t.Fatal("public list included cases from a disabled region")
		}
		f.api(http.MethodGet, path, nil, access, "").want(t, http.StatusOK)
	})
}

func (f caseTestFixture) testCaseSpatialViews(t *testing.T) {
	reporter, access := f.reporter(t)
	body := f.publication(t)
	body.Location.Lon -= 0.3
	candidate := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	body.DraftID = newID(t)
	noPoint := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	f.exec(t, "UPDATE public.case_locations SET public_position = NULL WHERE case_id = $1", noPoint.ID)
	list := "/cases?region_id=" + f.regionID
	exact := geo.Point{Lat: body.Location.Lat, Lon: body.Location.Lon}
	if candidate.PublicPoint == nil || math.Hypot(candidate.PublicPoint.Lat-exact.Lat, candidate.PublicPoint.Lon-exact.Lon) < 0.0001 {
		t.Fatal("the spatial fixture did not separate the public and exact points")
	}
	bbox := func(p geo.Point) string {
		const span = 0.00001
		return fmt.Sprintf("&bbox=%.9f,%.9f,%.9f,%.9f", p.Lon-span, p.Lat-span, p.Lon+span, p.Lat+span)
	}
	near := func(p geo.Point) string {
		return fmt.Sprintf("&near=%.9f,%.9f&radius_m=1", p.Lon, p.Lat)
	}
	for _, filter := range []func(geo.Point) string{bbox, near} {
		safe := decode[casePage[caseObject]](t, f.api(http.MethodGet, list+filter(*candidate.PublicPoint), nil, "", ""), http.StatusOK)
		if len(safe.Items) != 1 || safe.Next != nil {
			t.Fatal("spatial search did not use only defined public points")
		}
		assertPublicCase(t, safe.Items[0], candidate.ID, candidate.PublicPoint)
		probe := decode[casePage[caseObject]](t, f.api(http.MethodGet, list+filter(exact), nil, "", ""), http.StatusOK)
		if probe.Items == nil || len(probe.Items) != 0 || probe.Next != nil {
			t.Fatal("a spatial search matched the exact point")
		}
	}
	nonSpatial := decode[casePage[caseObject]](t, f.api(http.MethodGet, list, nil, "", ""), http.StatusOK)
	found := false
	for _, item := range nonSpatial.Items {
		if caseString(item, "id") == noPoint.ID {
			assertPublicCase(t, item, noPoint.ID, nil)
			found = true
		}
	}
	if !found {
		t.Fatal("non-spatial results omitted a listed case without a public point")
	}

	for _, query := range []string{bbox(exact) + near(exact), "&exact_position=1", "&near=0,0", "&bbox=5,0,4,1"} {
		wantError(t, f.api(http.MethodGet, list+query, nil, "", ""), http.StatusBadRequest, "VALIDATION_FAILED")
	}
	wantError(t, f.api(http.MethodGet, list+"&bbox=-150,-45,-140,-30&limit=1", nil, "", ""), http.StatusConflict, "ZOOM_IN_REQUIRED")

	// Tie the public points and put one exact point at the search center. The
	// radius cursor must still use public distance and then ID.
	f.exec(t, `
		UPDATE public.case_locations AS loc
		SET exact_position = c.public_position, public_position = c.public_position
		FROM public.case_locations AS c WHERE c.case_id = $1 AND loc.case_id = $2`, candidate.ID, noPoint.ID)
	tied := []string{candidate.ID, noPoint.ID}
	slices.Sort(tied)
	radius := list + near(*candidate.PublicPoint) + "&limit=1"
	page := decode[casePage[caseObject]](t, f.api(http.MethodGet, radius, nil, "", ""), http.StatusOK)
	if len(page.Items) != 1 || page.Next == nil {
		t.Fatal("the first radius page did not preserve the public-distance tie")
	}
	assertPublicCase(t, page.Items[0], tied[0], candidate.PublicPoint)
	tail := decode[casePage[caseObject]](t, f.api(http.MethodGet, radius+"&cursor="+url.QueryEscape(*page.Next), nil, "", ""), http.StatusOK)
	if len(tail.Items) != 1 || tail.Next != nil {
		t.Fatal("the radius cursor skipped or repeated a case with the same public distance")
	}
	assertPublicCase(t, tail.Items[0], tied[1], candidate.PublicPoint)
	f.exec(t, "UPDATE public.case_locations SET public_position = NULL WHERE case_id = $1", noPoint.ID)

	t.Run("applies the regional radius cap", func(t *testing.T) {
		f.exec(t, `UPDATE public.service_regions SET policy_config =
			policy_config || '{"responder_radius_max_m": 1000}'::jsonb WHERE id = $1`, f.regionID)
		t.Cleanup(func() {
			f.exec(t, "UPDATE public.service_regions SET policy_config = policy_config - 'responder_radius_max_m' WHERE id = $1", f.regionID)
		})
		search := fmt.Sprintf("near=%.9f,%.9f&radius_m=1001", candidate.PublicPoint.Lon, candidate.PublicPoint.Lat)
		for _, path := range []string{"/cases?" + search, list + "&" + search} {
			wantError(t, f.api(http.MethodGet, path, nil, "", ""), http.StatusConflict, "ZOOM_IN_REQUIRED")
		}
	})

	// Add one more public point than the cap without using the publication quota.
	f.exec(t, `
		WITH extra_cases AS (
			INSERT INTO public.cases (
				author_id, client_request_id, create_digest, ugc_rules_version, region_id, animal_type, situation,
				observations, urgency, status, visibility, observed_at, created_at, updated_at
			)
			SELECT author_id, gen_random_uuid(), create_digest, ugc_rules_version, region_id, animal_type, situation,
				observations, urgency, status, visibility, observed_at, created_at, updated_at
			FROM public.cases CROSS JOIN generate_series(1, 500)
			WHERE id = $1
			RETURNING id
		)
		INSERT INTO public.case_locations (case_id, exact_position, public_position, source, updated_at)
		SELECT extra_cases.id, loc.exact_position, loc.public_position, loc.source, loc.updated_at
		FROM extra_cases CROSS JOIN public.case_locations AS loc WHERE loc.case_id = $1`, candidate.ID)
	for _, filter := range []func(geo.Point) string{bbox, near} {
		wantError(t, f.api(http.MethodGet, list+filter(*candidate.PublicPoint)+"&limit=1", nil, "", ""), http.StatusConflict, "ZOOM_IN_REQUIRED")
	}
	f.exec(t, "UPDATE public.case_locations SET public_position = NULL WHERE case_id = $1", candidate.ID)
	for _, filter := range []func(geo.Point) string{bbox, near} {
		page := decode[casePage[caseObject]](t, f.api(http.MethodGet, list+filter(*candidate.PublicPoint)+"&limit=1", nil, "", ""), http.StatusOK)
		if len(page.Items) != 1 || page.Next == nil {
			t.Fatal("a permitted viewport at the point cap could not be paginated")
		}
	}
}

func (f caseTestFixture) testCaseUpdate(t *testing.T) {
	reporter, access := f.reporter(t)
	_, outsider := f.reporter(t)
	body := f.publication(t)
	original := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	path := "/cases/" + original.ID
	location := body.Location
	location.Lon += 0.1
	update := map[string]any{"location": location, "description": nil}
	const version = `"1"`
	key := newID(t)
	wantError(t, f.patchCase(path, update, "", key, version), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, f.patchCase(path, update, outsider, key, version), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.patchCase(path, update, access, key, ""), http.StatusPreconditionRequired, "VERSION_REQUIRED")
	wantError(t, f.patchCase(path, update, access, key, "1"), http.StatusBadRequest, "VALIDATION_FAILED")
	wantError(t, f.patchCase(path, update, access, "", version), http.StatusBadRequest, "VALIDATION_FAILED")
	wantError(t, f.patchCase(path, map[string]any{"version": 2}, access, key, version), http.StatusBadRequest, "VALIDATION_FAILED")
	outside := location
	outside.Lon = -150
	wantError(t, f.patchCase(path, map[string]any{"location": outside}, access, key, version), http.StatusBadRequest, "OUTSIDE_SERVICE_AREA")

	initial := f.readCaseUpdateFacts(t, original.ID)
	t.Run("outbox failure rolls back the edit and leaves the same key retryable", func(t *testing.T) {
		f.caseDDL(t, `
			CREATE FUNCTION public.demo_fail_location_outbox() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF EXISTS (SELECT 1 FROM public.case_events WHERE id = NEW.event_id AND type = 'location_updated') THEN
					RAISE EXCEPTION 'DEMO location outbox failure';
				END IF;
				RETURN NEW;
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_location_outbox()") })
		f.caseDDL(t, `
			CREATE TRIGGER demo_fail_location_outbox BEFORE INSERT ON public.outbox_jobs
			FOR EACH ROW EXECUTE FUNCTION public.demo_fail_location_outbox()`)
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_location_outbox ON public.outbox_jobs") })

		wantError(t, f.patchCase(path, update, access, key, version), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		current := decode[publishedCase](t, f.api(http.MethodGet, path, nil, access, ""), http.StatusOK)
		if !reflect.DeepEqual(current, original) || f.readCaseUpdateFacts(t, original.ID) != initial {
			t.Fatal("the failed outbox write left updated state, a version, event, job or retry record")
		}
	})

	keys := []string{key, newID(t)}
	var results [2]response
	var writes sync.WaitGroup
	start := make(chan struct{})
	for i, candidateKey := range keys {
		writes.Go(func() {
			<-start
			results[i] = f.patchCase(path, update, access, candidateKey, version)
		})
	}
	close(start)
	writes.Wait()
	winner, loser := 0, 1
	if results[1].status == http.StatusOK {
		winner, loser = loser, winner
	}
	changed := decode[publishedCase](t, results[winner], http.StatusOK)
	assertCaseNoStore(t, results[winner])
	wantError(t, results[loser], http.StatusConflict, "VERSION_CONFLICT")
	if changed.Version != original.Version+1 || changed.RegionID != f.regionID || changed.Location == nil ||
		!reflect.DeepEqual(*changed.Location, location) || changed.Description != nil || changed.PublicPoint == nil ||
		changed.PublicPoint.Lat == location.Lat && changed.PublicPoint.Lon == location.Lon ||
		reflect.DeepEqual(changed.PublicPoint, original.PublicPoint) {
		t.Fatal("the accepted edit did not update the exact point, public projection and reporter fields")
	}
	facts := f.readCaseUpdateFacts(t, original.ID)
	if facts.Version != initial.Version+1 || facts.Events != initial.Events+1 || facts.SafeMoves != initial.SafeMoves+1 ||
		facts.Jobs != initial.Jobs+1 || facts.Keys != initial.Keys+1 {
		t.Fatal("the successful versioned edit did not commit exactly one safe move event, dispatch job and update key")
	}
	replay := decode[publishedCase](t, f.patchCase(path, update, access, keys[winner], version), http.StatusOK)
	if !reflect.DeepEqual(replay, changed) || f.readCaseUpdateFacts(t, original.ID) != facts {
		t.Fatal("a replay did not return the committed case with unchanged event, version and outbox state")
	}
	wantError(t, f.patchCase(path, map[string]any{"description": "DEMO changed command"}, access, keys[winner], version),
		http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")

	assertPublicCase(t, decode[caseObject](t, f.api(http.MethodGet, path, nil, outsider, ""), http.StatusOK), original.ID, changed.PublicPoint)
	public := decode[casePage[caseObject]](t, f.api(http.MethodGet, path+"/events", nil, outsider, ""), http.StatusOK)
	if public.View != "safe" || len(public.Items) != 1 || public.Next != nil {
		t.Fatal("a location edit escaped the public event allowlist")
	}
	assertEvent(t, public.Items[0], "created", false)
	history := path + "/events?limit=1"
	first := decode[casePage[caseObject]](t, f.api(http.MethodGet, history, nil, access, ""), http.StatusOK)
	if first.View != "private" || len(first.Items) != 1 || first.Next == nil {
		t.Fatal("reporter history did not paginate both creation and location change")
	}
	next := "&cursor=" + url.QueryEscape(*first.Next)
	wantError(t, f.api(http.MethodGet, history+next, nil, outsider, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	tail := decode[casePage[caseObject]](t, f.api(http.MethodGet, history+next, nil, access, ""), http.StatusOK)
	if tail.View != "private" || len(tail.Items) != 1 || tail.Next != nil {
		t.Fatal("reporter history did not return the remaining event")
	}
	assertEvent(t, first.Items[0], "created", true)
	assertEvent(t, tail.Items[0], "location_updated", true)

	f.api(http.MethodPost, "/auth/logout", nil, access, "").want(t, http.StatusNoContent)
	revoked := f.patchCase(path, update, access, keys[winner], version)
	wantError(t, revoked, http.StatusUnauthorized, "AUTH_REQUIRED")
	if strings.Contains(string(revoked.body), body.Landmark) || strings.Contains(string(revoked.body), `"location"`) {
		t.Fatal("a revoked replay disclosed reporter-only location data")
	}
	wantError(t, f.api(http.MethodGet, path, nil, access, ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	if f.readCaseUpdateFacts(t, original.ID) != facts {
		t.Fatal("a revoked replay changed the case, event, outbox or key state")
	}
}

func (f caseTestFixture) testCaseContactUpdate(t *testing.T) {
	reporter, access := f.reporter(t)
	body := f.publication(t)
	original := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	path := "/cases/" + original.ID

	const phone = "+12025550123"
	contact := func(phone any, sharing bool, assignment string) map[string]any {
		fields := map[string]any{"phone": phone, "share_with_assignee": sharing}
		if assignment != "" {
			fields["assignment_id"] = assignment
		}
		return map[string]any{"contact_sharing": fields}
	}
	key := newID(t)
	before := f.readCaseUpdateFacts(t, original.ID)
	wantError(t, f.patchCase(path, contact(phone, true, newID(t)), access, key, `"1"`),
		http.StatusConflict, "CASE_ASSIGNMENT_CHANGED")
	if f.readCaseUpdateFacts(t, original.ID) != before {
		t.Fatal("a contact update with no matching grant changed the case")
	}
	saved := decode[caseObject](t, f.patchCase(path, contact(phone, false, ""), access, key, `"1"`), http.StatusOK)
	if caseString(saved, "reporter_phone") != phone {
		t.Fatal("the reporter could not read their saved contact")
	}
	public := decode[caseObject](t, f.api(http.MethodGet, path, nil, "", ""), http.StatusOK)
	assertPublicCase(t, public, original.ID, original.PublicPoint)
	cleared := decode[caseObject](t, f.patchCase(path, contact(nil, false, ""), access, newID(t), `"2"`), http.StatusOK)
	replayed := decode[caseObject](t, f.patchCase(path, contact(phone, false, ""), access, key, `"1"`), http.StatusOK)
	if string(cleared["reporter_phone"]) != "null" || !reflect.DeepEqual(replayed, cleared) {
		t.Fatal("replay returned superseded reporter contact")
	}
	privateHistory := decode[casePage[caseObject]](t, f.api(http.MethodGet, path+"/events", nil, access, ""), http.StatusOK)
	if len(privateHistory.Items) != 3 {
		t.Fatal("contact updates did not add two private events")
	}
	assertEvent(t, privateHistory.Items[1], "case_updated", true)
	assertEvent(t, privateHistory.Items[2], "case_updated", true)
}

func (f caseTestFixture) patchCase(path string, body any, access, key, version string) response {
	headers := http.Header{}
	if access != "" {
		headers.Set("Authorization", "Bearer "+access)
	}
	if key != "" {
		headers.Set("Idempotency-Key", key)
	}
	if version != "" {
		headers.Set("If-Match", version)
	}
	return f.request(http.MethodPatch, apiURL+path, body, headers)
}

type caseUpdateFacts struct {
	Version, Events, SafeMoves, Jobs, Keys int
}

func (f caseTestFixture) readCaseUpdateFacts(t *testing.T, id string) caseUpdateFacts {
	t.Helper()
	var state caseUpdateFacts
	err := f.db.QueryRow(f.ctx, `
		SELECT c.version,
		       (SELECT count(*) FROM public.case_events WHERE case_id = c.id),
		       (SELECT count(*) FROM public.case_events WHERE case_id = c.id AND type = 'location_updated'
		        AND actor_id = c.author_id AND safe_payload = '{}'::jsonb),
		       (SELECT count(*) FROM public.outbox_jobs j JOIN public.case_events e ON e.id = j.event_id
		        WHERE e.case_id = c.id AND e.type = 'location_updated' AND j.kind IN ('evaluate_case_dispatch', 'case_location_changed')
		        AND j.dedup_key = j.kind || ':' || e.id::text),
		       (SELECT count(*) FROM public.idempotency_records WHERE case_id = c.id AND operation = 'case.update')
		FROM public.cases c WHERE c.id = $1`, id).Scan(&state.Version, &state.Events, &state.SafeMoves, &state.Jobs, &state.Keys)
	if err != nil {
		t.Fatal("could not read the isolated case update state")
	}
	return state
}

func assertPublicCase(t *testing.T, item caseObject, id string, point *geo.Point) {
	t.Helper()
	assertCaseFields(t, item, "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district")
	if caseString(item, "id") != id || caseString(item, "animal_type") != "dog" ||
		caseString(item, "situation") != "injured" || caseString(item, "status") != "open" {
		t.Fatal("public case did not preserve its safe fields")
	}
	if point == nil {
		if string(item["approximate_point"]) != "null" {
			t.Fatal("a case without a public point returned spatial data")
		}
		return
	}
	var position caseObject
	var parsed geo.Point
	if json.Unmarshal(item["approximate_point"], &position) != nil || json.Unmarshal(item["approximate_point"], &parsed) != nil || parsed != *point {
		t.Fatal("public case did not return the stored approximate point")
	}
	assertCaseFields(t, position, "lat", "lon")
}

func assertEvent(t *testing.T, item caseObject, eventType string, private bool) {
	t.Helper()
	fields := []string{"id", "type", "created_at"}
	if private {
		fields = append(fields, "actor_label", "outcome", "observation")
		if string(item["outcome"]) != "null" || string(item["observation"]) != "null" {
			t.Fatal("reporter event supplied details outside its type allowlist")
		}
	}
	assertCaseFields(t, item, fields...)
	if caseString(item, "id") == "" || caseString(item, "type") != eventType {
		t.Fatal("history returned an unexpected event")
	}
}

func assertCaseFields(t *testing.T, object caseObject, fields ...string) {
	t.Helper()
	if len(object) != len(fields) {
		t.Fatalf("expected %d allowlisted fields, received %d", len(fields), len(object))
	}
	for _, field := range fields {
		if _, present := object[field]; !present {
			t.Fatalf("missing allowlisted field %s", field)
		}
	}
}

func caseString(item caseObject, field string) string {
	var value string
	_ = json.Unmarshal(item[field], &value)
	return value
}

func assertCaseNoStore(t *testing.T, r response) {
	t.Helper()
	if !strings.Contains(r.header.Get("Cache-Control"), "no-store") {
		t.Fatal("a grant-dependent case response was cacheable")
	}
}
