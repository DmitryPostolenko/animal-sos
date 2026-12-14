package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	regions "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type caseTestFixture struct {
	fixture
	regionID string
	ugcRules string
}

type publicationLocation struct {
	Lat       float64  `json:"lat"`
	Lon       float64  `json:"lon"`
	Source    string   `json:"source"`
	AccuracyM *float64 `json:"accuracy_m"`
}

type casePublication struct {
	DraftID      string              `json:"client_request_id"`
	UGCRules     string              `json:"ugc_rules_version,omitempty"`
	Animal       string              `json:"animal_type"`
	Situation    string              `json:"situation"`
	ObservedAt   time.Time           `json:"observed_at"`
	Observations []string            `json:"observations"`
	Urgency      string              `json:"urgency"`
	Location     publicationLocation `json:"location"`
	Landmark     string              `json:"private_landmark"`
	Description  string              `json:"description"`
	Nearby       bool                `json:"reporter_is_nearby"`
	RelatedID    string              `json:"related_case_id,omitempty"`
}

type publishedCase struct {
	ID            string               `json:"id"`
	ReporterID    string               `json:"reporter_id"`
	RegionID      string               `json:"region_id"`
	Status        string               `json:"status"`
	Response      string               `json:"response_state"`
	Version       int                  `json:"version"`
	Animal        string               `json:"animal_type"`
	Situation     string               `json:"situation"`
	ObservedAt    time.Time            `json:"observed_at"`
	Observations  []string             `json:"observations"`
	Urgency       string               `json:"urgency"`
	Location      *publicationLocation `json:"location"`
	PublicPoint   *geo.Point           `json:"approximate_point"`
	Landmark      *string              `json:"private_landmark"`
	Description   *string              `json:"description"`
	Nearby        bool                 `json:"reporter_is_nearby"`
	RelatedID     *string              `json:"related_case_id"`
	ReporterPhone *string              `json:"reporter_phone"`
	Assignment    *json.RawMessage     `json:"assignment"`
	Media         []json.RawMessage    `json:"media"`
}

func TestCaseCreationIntegration(t *testing.T) {
	if os.Getenv("ASOS_CASE_INTEGRATION") != "1" {
		t.Skip("requires the isolated Compose API, PostGIS and Mailpit services")
	}
	f := newCaseTestFixture(t, true)
	t.Run("validates the request, policy versions and coverage", f.testCaseValidation)
	t.Run("recovers lost and concurrent submissions across HTTP key expiry and respects quota", f.testCaseRetryAndQuota)
	t.Run("rolls back publication when the outbox insert fails", f.testCaseRollback)
	t.Run("checks current related case access on creation and replay", f.testRelatedCase)
	t.Run("checks current account and session access on replay", f.testCaseRevocation)
}

func TestCasePublicationReadOnly(t *testing.T) {
	if os.Getenv("ASOS_CASE_READ_ONLY") != "1" {
		t.Skip("requires the isolated Compose API in read-only mode, PostGIS and Mailpit services")
	}
	f := newCaseTestFixture(t, false)
	account, access := f.reporter(t)
	before := f.caseTableCounts(t)
	wantError(t, f.createCase(f.publication(t), access, newID(t)), http.StatusForbidden, "SERVICE_READ_ONLY")
	if f.caseTableCounts(t) != before {
		t.Fatal("read-only mode left persisted publication artifacts")
	}
	f.assertCaseCount(t, account, 0)
}

func newCaseTestFixture(t *testing.T, reportsEnabled bool) caseTestFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	t.Cleanup(cancel)
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("could not configure the local database connection")
	}
	t.Cleanup(db.Close)
	if err := db.Ping(ctx); err != nil {
		t.Fatal("could not reach the local database")
	}

	f := caseTestFixture{
		fixture:  fixture{ctx: ctx, client: &http.Client{Timeout: 8 * time.Second}, db: db},
		regionID: newID(t),
	}
	f.exec(t, `
		INSERT INTO public.service_regions (id, name, polygon, enabled, timezone, locale, policy_config)
		VALUES ($1, 'DEMO Case Coverage',
		        ST_GeomFromText('POLYGON ((-145 -38, -144 -38, -144 -37, -145 -37, -145 -38))', 4326),
		        true, 'Etc/UTC', 'en', '{"public_grid_m":1000}')`, f.regionID)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(f.ctx), 5*time.Second)
		defer cancel()
		cleanup := f.fixture
		cleanup.ctx = ctx
		cleanup.exec(t, "UPDATE public.service_regions SET enabled = false WHERE id = $1", f.regionID)
	})

	settings := decode[struct {
		Terms    string          `json:"terms_version"`
		Privacy  string          `json:"privacy_version"`
		UGCRules string          `json:"ugc_rules_version"`
		Mode     string          `json:"service_mode"`
		Enabled  []string        `json:"enabled_region_ids"`
		Flags    map[string]bool `json:"flags"`
	}](t, f.api(http.MethodGet, "/config", nil, "", ""), http.StatusOK)
	f.terms, f.privacy, f.ugcRules = settings.Terms, settings.Privacy, settings.UGCRules
	mode := "read_only"
	if reportsEnabled {
		mode = "normal"
	}
	flag, flagPresent := settings.Flags["reports_enabled"]
	if f.terms == "" || f.privacy == "" || f.ugcRules == "" ||
		!slices.Contains(settings.Enabled, f.regionID) || !flagPresent || flag != reportsEnabled || settings.Mode != mode {
		t.Fatal("public config did not expose current policy and the effective reporting mode")
	}
	return f
}

func (f caseTestFixture) reporter(t *testing.T) (string, string) {
	t.Helper()
	s := f.signIn(t, demoEmail(t), "")
	profile := decode[profile](t, f.api(http.MethodGet, "/me", nil, s.Access, ""), http.StatusOK)
	return profile.ID, s.Access
}

func (f caseTestFixture) publication(t *testing.T) casePublication {
	t.Helper()
	return casePublication{
		DraftID: newID(t), UGCRules: f.ugcRules, Animal: "dog", Situation: "injured",
		ObservedAt:   time.Now().UTC().Add(-time.Minute).Truncate(time.Second),
		Observations: []string{"cannot_stand"}, Urgency: "urgent",
		Location: publicationLocation{Lat: -37.423456, Lon: -144.423456, Source: "manual"},
		Landmark: "DEMO fixture landmark", Description: "DEMO private observation", Nearby: true,
	}
}

func (f caseTestFixture) createCase(command any, access, key string) response {
	return f.api(http.MethodPost, "/cases", command, access, key)
}

func (f caseTestFixture) testCaseValidation(t *testing.T) {
	account, access := f.reporter(t)
	body, key := f.publication(t), newID(t)

	wantError(t, f.createCase(body, "", key), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, f.createCase(body, access, ""), http.StatusBadRequest, "VALIDATION_FAILED")

	withMedia := struct {
		casePublication
		MediaIDs []string `json:"media_ids"`
	}{body, []string{newID(t)}}
	wantError(t, f.createCase(withMedia, access, key), http.StatusBadRequest, "VALIDATION_FAILED")

	for _, tc := range []struct {
		name   string
		change func(*casePublication)
		status int
		code   string
	}{
		{"GPS without confirmation", func(c *casePublication) { c.Location.Source = "gps" }, http.StatusBadRequest, "VALIDATION_FAILED"},
		{"future observation", func(c *casePublication) { c.ObservedAt = time.Now().UTC().Add(6 * time.Minute) }, http.StatusBadRequest, "VALIDATION_FAILED"},
		{"missing UGC version", func(c *casePublication) { c.UGCRules = "" }, http.StatusBadRequest, "VALIDATION_FAILED"},
		{"stale UGC version", func(c *casePublication) { c.UGCRules += "-old" }, http.StatusConflict, "DOCUMENT_VERSION_CONFLICT"},
		{"outside coverage", func(c *casePublication) { c.Location.Lon = -150 }, http.StatusBadRequest, "OUTSIDE_SERVICE_AREA"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := body
			tc.change(&changed)
			wantError(t, f.createCase(changed, access, key), tc.status, tc.code)
		})
	}

	f.exec(t, "DELETE FROM public.identity_document_acceptances WHERE account_id = $1", account)
	wantError(t, f.createCase(body, access, key), http.StatusConflict, "DOCUMENT_VERSION_CONFLICT")
	f.assertCaseCount(t, account, 0)
	f.exec(t, `
		INSERT INTO public.identity_document_acceptances (account_id, terms_version, privacy_version, accepted_at)
		VALUES ($1, $2, $3, statement_timestamp())`, account, f.terms, f.privacy)
	result := f.assertPublished(t, f.createCase(body, access, key), account, body)
	f.assertPublicationStored(t, result, account, key, body)

	f.exec(t, "UPDATE public.service_regions SET enabled = false WHERE id = $1", f.regionID)
	defer f.exec(t, "UPDATE public.service_regions SET enabled = true WHERE id = $1", f.regionID)
	replayed := f.assertPublished(t, f.createCase(body, access, key), account, body)
	if replayed.ID != result.ID || !reflect.DeepEqual(replayed.PublicPoint, result.PublicPoint) {
		t.Fatal("disabling coverage lost the committed publication projection")
	}
	wantError(t, f.createCase(f.publication(t), access, newID(t)), http.StatusBadRequest, "OUTSIDE_SERVICE_AREA")
	f.assertCaseCount(t, account, 1)
}

func (f caseTestFixture) testCaseRetryAndQuota(t *testing.T) {
	account, access := f.reporter(t)
	body, key := f.publication(t), newID(t)
	f.discardPublicationResponse(t, body, access, key)
	created := f.assertPublished(t, f.createCase(body, access, key), account, body)
	f.assertPublicationStored(t, created, account, key, body)

	changed := body
	changed.Description = "DEMO different original command"
	wantError(t, f.createCase(changed, access, key), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	wantError(t, f.createCase(changed, access, newID(t)), http.StatusConflict, "CLIENT_REQUEST_ID_REUSED")

	afterConflict := f.assertPublished(t, f.createCase(body, access, key), account, body)
	if !reflect.DeepEqual(afterConflict, created) {
		t.Fatal("a rejected body changed the committed publication receipt")
	}
	f.assertPublicationStored(t, afterConflict, account, key, body)
	f.assertCaseCount(t, account, 1)

	concurrent, concurrentKey := f.publication(t), newID(t)
	firstReply, secondReply := race(func() response { return f.createCase(concurrent, access, concurrentKey) })
	first := f.assertPublished(t, firstReply, account, concurrent)
	second := f.assertPublished(t, secondReply, account, concurrent)
	if first.ID != second.ID || first.ID == created.ID || !reflect.DeepEqual(first, second) {
		t.Fatal("concurrent requests did not return a single committed result")
	}
	f.assertPublicationStored(t, first, account, concurrentKey, concurrent)
	f.assertCaseCount(t, account, 2)

	f.exec(t, "UPDATE public.idempotency_records SET expires_at = statement_timestamp() - interval '1 second' WHERE case_id = $1", created.ID)
	wantError(t, f.createCase(changed, access, key), http.StatusConflict, "CLIENT_REQUEST_ID_REUSED")
	replayed := f.assertPublished(t, f.createCase(body, access, key), account, body)
	if replayed.ID != created.ID {
		t.Fatal("an expired HTTP key lost the durable draft binding")
	}
	f.assertPublicationStored(t, replayed, account, key, body)

	// Changing the fixture's current private state distinguishes reconstruction
	// from a stored copy of the original response body.
	projection := body
	projection.Description = "DEMO current private observation"
	f.exec(t, "UPDATE public.case_private_details SET description = $1 WHERE case_id = $2", projection.Description, created.ID)
	newKey := newID(t)
	current := f.assertPublished(t, f.createCase(body, access, newKey), account, projection)
	if current.ID != created.ID {
		t.Fatal("a new HTTP key lost the durable draft binding")
	}

	for range 3 {
		f.createCase(f.publication(t), access, newID(t)).want(t, http.StatusCreated)
	}
	limited, limitedKey := f.publication(t), newID(t)
	limitedReply := f.createCase(limited, access, limitedKey)
	wantError(t, limitedReply, http.StatusTooManyRequests, "RATE_LIMITED")
	wait, err := strconv.Atoi(limitedReply.header.Get("Retry-After"))
	if err != nil || wait < 1 || wait > 3600 {
		t.Fatal("publication quota rejection did not include a valid retry delay")
	}
	f.createCase(body, access, newKey).want(t, http.StatusCreated)
	f.assertCaseCount(t, account, 5)

	f.exec(t, "UPDATE public.cases SET created_at = statement_timestamp() - interval '61 minutes' WHERE id = $1", first.ID)
	f.createCase(limited, access, limitedKey).want(t, http.StatusCreated)
	f.assertCaseCount(t, account, 6)
}

func (f caseTestFixture) discardPublicationResponse(t *testing.T, command casePublication, access, key string) {
	t.Helper()
	data, err := json.Marshal(command)
	if err != nil {
		t.Fatal("could not encode the synthetic case")
	}
	req, err := http.NewRequestWithContext(f.ctx, http.MethodPost, apiURL+"/cases", bytes.NewReader(data))
	if err != nil {
		t.Fatal("could not construct the publication request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Idempotency-Key", key)
	res, err := f.client.Do(req)
	if err != nil {
		t.Fatal("initial publication transport failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("initial publication returned HTTP %d", res.StatusCode)
	}
	// Discard the response without reading the new case ID.
}

func (f caseTestFixture) testRelatedCase(t *testing.T) {
	owner, ownerAccess := f.reporter(t)
	targetBody := f.publication(t)
	target := f.assertPublished(t, f.createCase(targetBody, ownerAccess, newID(t)), owner, targetBody)
	other, otherAccess := f.reporter(t)
	body := f.publication(t)
	body.RelatedID, body.Description = target.ID, "DEMO independent related observation"
	key := newID(t)
	linked := f.assertPublished(t, f.createCase(body, otherAccess, key), other, body)

	f.exec(t, "UPDATE public.cases SET visibility = 'hidden' WHERE id = $1", target.ID)
	redacted := body
	redacted.RelatedID = ""
	if f.assertPublished(t, f.createCase(body, otherAccess, key), other, redacted).ID != linked.ID {
		t.Fatal("a visibility change lost the committed related case")
	}
	denied := body
	denied.DraftID = newID(t)
	wantError(t, f.createCase(denied, otherAccess, newID(t)), http.StatusNotFound, "NOT_FOUND")
	denied.RelatedID = newID(t)
	wantError(t, f.createCase(denied, otherAccess, newID(t)), http.StatusNotFound, "NOT_FOUND")

	ownRelated := f.publication(t)
	ownRelated.RelatedID = target.ID
	f.assertPublished(t, f.createCase(ownRelated, ownerAccess, newID(t)), owner, ownRelated)
	f.assertCaseCount(t, owner, 2)
	f.assertCaseCount(t, other, 1)
}

func (f caseTestFixture) testCaseRevocation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		revoke func(*testing.T, string, string)
	}{
		{"logout", func(t *testing.T, _, access string) {
			f.api(http.MethodPost, "/auth/logout", nil, access, "").want(t, http.StatusNoContent)
		}},
		{"suspension", func(t *testing.T, account, _ string) {
			f.exec(t, "UPDATE public.identity_accounts SET status = 'suspended' WHERE id = $1", account)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account, access := f.reporter(t)
			body, key := f.publication(t), newID(t)
			f.assertPublished(t, f.createCase(body, access, key), account, body)
			tc.revoke(t, account, access)

			for _, retryKey := range []string{key, newID(t)} {
				reply := f.createCase(body, access, retryKey)
				wantError(t, reply, http.StatusUnauthorized, "AUTH_REQUIRED")
				if bytes.Contains(reply.body, []byte(body.Description)) || bytes.Contains(reply.body, []byte(body.Landmark)) {
					t.Fatal("revoked reporter's replay disclosed private case text")
				}
			}
			f.assertCaseCount(t, account, 1)
		})
	}
}

func (f caseTestFixture) testCaseRollback(t *testing.T) {
	account, access := f.reporter(t)
	body, key := f.publication(t), newID(t)
	before := f.caseTableCounts(t)

	t.Run("injected insert failure", func(t *testing.T) {
		f.caseDDL(t, `
			CREATE FUNCTION public.demo_fail_case_outbox() RETURNS trigger
			LANGUAGE plpgsql AS $$
			BEGIN
				RAISE EXCEPTION 'DEMO case outbox failure';
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_case_outbox()") })
		f.caseDDL(t, `
			CREATE TRIGGER demo_fail_case_outbox BEFORE INSERT ON public.outbox_jobs
			FOR EACH ROW EXECUTE FUNCTION public.demo_fail_case_outbox()`)
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_case_outbox ON public.outbox_jobs") })

		wantError(t, f.createCase(body, access, key), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if after := f.caseTableCounts(t); after != before {
			t.Fatal("the failed transaction left case, private data, event, outbox or idempotency rows")
		}
	})

	result := f.assertPublished(t, f.createCase(body, access, key), account, body)
	f.assertPublicationStored(t, result, account, key, body)
	f.assertCaseCount(t, account, 1)
}

func (f caseTestFixture) caseDDL(t *testing.T, statement string) {
	t.Helper()
	if _, err := f.db.Exec(f.ctx, statement); err != nil {
		t.Fatal("could not configure the isolated outbox failure fixture")
	}
}

func (f caseTestFixture) caseTableCounts(t *testing.T) [6]int {
	t.Helper()
	var counts [6]int
	err := f.db.QueryRow(f.ctx, `
		SELECT (SELECT count(*) FROM public.cases),
		       (SELECT count(*) FROM public.case_locations),
		       (SELECT count(*) FROM public.case_private_details),
		       (SELECT count(*) FROM public.case_events),
		       (SELECT count(*) FROM public.idempotency_records),
		       (SELECT count(*) FROM public.outbox_jobs)`).Scan(
		&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5])
	if err != nil {
		t.Fatal("could not count case artifacts in the isolated database")
	}
	return counts
}

func (f caseTestFixture) assertCaseCount(t *testing.T, account string, want int) {
	t.Helper()
	var actual int
	err := f.db.QueryRow(f.ctx, "SELECT count(*) FROM public.cases WHERE author_id = $1", account).Scan(&actual)
	if err != nil || actual != want {
		t.Fatalf("expected %d committed cases for the synthetic reporter", want)
	}
}

func (f caseTestFixture) assertPublished(t *testing.T, r response, reporter string, body casePublication) publishedCase {
	t.Helper()
	result := decode[publishedCase](t, r, http.StatusCreated)
	if !strings.Contains(r.header.Get("Cache-Control"), "no-store") ||
		result.ID == "" || result.ReporterID != reporter || result.RegionID != f.regionID ||
		result.Status != "open" || result.Response != "not_evaluated" || result.Version != 1 ||
		result.Media == nil || len(result.Media) != 0 || result.Assignment != nil || result.ReporterPhone != nil {
		t.Fatal("publication did not return the initial private case projection")
	}
	if result.Animal != body.Animal || result.Situation != body.Situation || !result.ObservedAt.Equal(body.ObservedAt) ||
		!slices.Equal(result.Observations, body.Observations) || result.Urgency != body.Urgency ||
		result.Location == nil || !reflect.DeepEqual(*result.Location, body.Location) ||
		result.Landmark == nil || *result.Landmark != body.Landmark ||
		result.Description == nil || *result.Description != body.Description || result.Nearby != body.Nearby {
		t.Fatal("publication did not preserve the reporter's confirmed observation")
	}
	if body.RelatedID == "" && result.RelatedID != nil ||
		body.RelatedID != "" && (result.RelatedID == nil || *result.RelatedID != body.RelatedID) {
		t.Fatal("publication did not apply current related case access to the projection")
	}
	return result
}

func (f caseTestFixture) assertPublicationStored(t *testing.T, result publishedCase, reporter, key string, body casePublication) {
	t.Helper()
	var region pgtype.UUID
	if err := region.Scan(f.regionID); err != nil {
		t.Fatal("could not parse the synthetic region identifier")
	}
	exact := geo.Point{Lat: body.Location.Lat, Lon: body.Location.Lon}
	public, err := regions.Spatial(f.db).PublicPoint(f.ctx, value.ID(region), exact, false)
	if err != nil || public == nil || *public == exact || result.PublicPoint == nil || *result.PublicPoint != *public {
		t.Fatal("publication did not use the configured privacy grid")
	}

	var (
		storedExact, storedPublic                 geo.Point
		source, landmark, description             string
		nearby                                    bool
		eventCount, outboxCount, idempotencyCount int
		keyDigest, commandDigest, createDigest    []byte
	)
	err = f.db.QueryRow(f.ctx, `
		SELECT ST_Y(l.exact_position::geometry), ST_X(l.exact_position::geometry),
		       ST_Y(l.public_position::geometry), ST_X(l.public_position::geometry),
		       l.source, l.private_landmark, p.description, p.reporter_is_nearby,
		       (SELECT count(*) FROM public.case_events WHERE case_id = c.id),
		       (SELECT count(*) FROM public.outbox_jobs j JOIN public.case_events ev ON ev.id = j.event_id WHERE ev.case_id = c.id),
		       (SELECT count(*) FROM public.idempotency_records WHERE case_id = c.id),
		       i.key_digest, i.command_digest, c.create_digest
		FROM public.cases c
		JOIN public.case_locations l ON l.case_id = c.id
		JOIN public.case_private_details p ON p.case_id = c.id
		JOIN public.case_events e ON e.case_id = c.id
		JOIN public.outbox_jobs o ON o.event_id = e.id
		JOIN public.idempotency_records i ON i.case_id = c.id AND i.account_id = c.author_id
		WHERE c.id = $1 AND c.author_id = $2 AND c.client_request_id = $3
		  AND c.ugc_rules_version = $4 AND c.visibility = 'listed' AND c.dispatch_generation = 1
		  AND e.sequence = 1 AND e.type = 'created' AND e.actor_id = c.author_id AND e.safe_payload = '{}'::jsonb
		  AND o.kind = 'evaluate_case_dispatch' AND o.dedup_key = o.kind || ':' || e.id::text AND o.status = 'pending'
		  AND i.operation = 'case.create' AND i.expires_at > statement_timestamp()`, result.ID, reporter, body.DraftID, body.UGCRules).Scan(
		&storedExact.Lat, &storedExact.Lon, &storedPublic.Lat, &storedPublic.Lon,
		&source, &landmark, &description, &nearby, &eventCount, &outboxCount, &idempotencyCount,
		&keyDigest, &commandDigest, &createDigest)
	if err != nil || storedExact != exact || storedPublic != *public || source != body.Location.Source ||
		landmark != body.Landmark || description != body.Description || nearby != body.Nearby {
		t.Fatal("case, location, private details, safe event and dispatch job were not committed together")
	}
	if eventCount != 1 || outboxCount != 1 || idempotencyCount != 1 {
		t.Fatal("publication created duplicate events, outbox jobs or HTTP key records")
	}
	rawHash := sha256.Sum256([]byte(key))
	if len(keyDigest) != 32 || len(commandDigest) != 32 || len(createDigest) != 32 ||
		bytes.Equal(keyDigest, rawHash[:]) || bytes.Equal(commandDigest, createDigest) {
		t.Fatal("publication did not store separate keyed retry digests")
	}
}
