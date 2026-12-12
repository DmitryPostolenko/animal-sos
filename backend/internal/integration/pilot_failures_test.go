package integration

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pilotRegion     = "59a620ad-9c21-4582-ae08-0242cdd31c9e"
	pilotDraft      = "05be53f4-9829-4f61-a675-729b98cdaa34"
	pilotReporter   = "pilot-failures-reporter@example.invalid"
	pilotAccessFile = "/run/pilot-probe/reporter-access"
	pilotFailedMail = "pilot-failures-outage@example.invalid"
	pilotAPI        = "http://api:8080"
	pilotWorker     = "http://worker:8080"
)

type pilotFailureFixture struct{ caseTestFixture }

func TestPilotFailures(t *testing.T) {
	if os.Getenv("ASOS_PILOT_FAILURE_DRILL") != "1" {
		t.Skip("requires the disposable stack started by scripts/pilot-failures.sh")
	}
	if os.Getenv("APP_ENV") != "dev" {
		t.Fatal("failure drill requires the development environment")
	}
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || config.ConnConfig.Host != "postgres" || config.ConnConfig.Database != "asos_failures" {
		t.Fatal("failure drill requires the isolated PostGIS service")
	}
	db, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal("could not configure the isolated database")
	}
	t.Cleanup(db.Close)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	client := &http.Client{Timeout: 6 * time.Second, Transport: transport}
	t.Cleanup(client.CloseIdleConnections)
	f := pilotFailureFixture{caseTestFixture{
		fixture: fixture{ctx: t.Context(), client: client, db: db}, regionID: pilotRegion,
	}}
	phase := os.Getenv("ASOS_PILOT_FAILURE_PHASE")
	t.Run(phase, func(t *testing.T) {
		switch phase {
		case "baseline":
			f.seedCase(t)
		case "smtp-unavailable":
			wantError(t, f.requestChallenge(pilotFailedMail, ""), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
			f.assertLive(t, pilotAPI)
			f.assertReadiness(t, pilotAPI, "ready", "ready")
			f.assertPublicReads(t, "open")
			t.Log("SMTP stopped: challenge 503 PROVIDER_UNAVAILABLE, API liveness/readiness 200, public reads 200")
		case "smtp-recovered":
			f.readSettings(t, true)
			creds := f.signIn(t, "pilot-failures-recovered@example.invalid", "")
			f.api(http.MethodGet, "/me", nil, creds.Access, "").want(t, http.StatusOK)
			t.Log("SMTP restored: a fresh challenge returned 202, Mailpit delivered the code and verification returned 200")
		case "worker-unavailable":
			f.queueInterruptedDelivery(t)
		case "worker-recovered":
			f.assertReadiness(t, pilotAPI, "ready", "ready")
			f.assertReadiness(t, pilotWorker, "ready", "")
			job := f.messageJob(t)
			f.awaitDelivery(t, job, 2)
			f.checkMessageInbox(t, job)
			t.Log("Worker restored: API and worker readiness 200, expired lease recovered on attempt 2, one inbox entry")
		case "database-unavailable":
			f.assertLive(t, pilotAPI)
			f.assertLive(t, pilotWorker)
			f.assertReadiness(t, pilotAPI, "unavailable", "unavailable")
			f.assertReadiness(t, pilotWorker, "unavailable", "")
			wantError(t, f.api(http.MethodGet, "/cases", nil, "", ""), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
			t.Log("PostGIS stopped: API and worker liveness 200, readiness 503 with database unavailable, public case list 503 PROVIDER_UNAVAILABLE")
		case "database-recovered":
			f.replayCommittedDelivery(t)
		case "budget-flags":
			f.checkDisabledFeatures(t)
		default:
			t.Fatal("choose a failure drill phase through scripts/pilot-failures.sh")
		}
	})
}

func (f pilotFailureFixture) seedCase(t *testing.T) {
	t.Helper()
	f.exec(t, `INSERT INTO public.service_regions (id, name, polygon, enabled, timezone, locale, policy_config)
		VALUES ($1, 'DEMO Pilot Failure Coverage',
		        ST_GeomFromText('POLYGON ((-145 -38, -144 -38, -144 -37, -145 -37, -145 -38))', 4326),
		        true, 'Etc/UTC', 'en', '{"public_grid_m":1000}')`, f.regionID)
	f.readSettings(t, true)
	creds := f.signIn(t, pilotReporter, "")
	// Carry only the disposable access token between phases in container memory.
	if err := os.WriteFile(pilotAccessFile, []byte(creds.Access), 0o600); err != nil {
		t.Fatal("could not retain the disposable reporter session for the next phase")
	}
	reporter := f.reporterSession(t)
	body := f.publication(t)
	body.DraftID = pilotDraft
	f.assertPublished(t, f.createCase(body, reporter.access, newID(t)), reporter.id, body)
	f.assertLive(t, pilotAPI)
	f.assertLive(t, pilotWorker)
	f.assertReadiness(t, pilotAPI, "ready", "ready")
	f.assertReadiness(t, pilotWorker, "ready", "")
	f.assertPublicReads(t, "open")
	t.Log("Baseline: API and worker liveness/readiness 200, publication 201 with manual location, public reads 200, auxiliary flags off")
}

func (f pilotFailureFixture) queueInterruptedDelivery(t *testing.T) {
	t.Helper()
	f.assertLive(t, pilotAPI)
	f.assertReadiness(t, pilotAPI, "ready", "unavailable")
	caseID := f.assertPublicReads(t, "open")
	f.readSettings(t, true)
	reporter := f.reporterSession(t)
	body := f.publication(t)
	responder := f.newAssignmentResponder(t, body.Location)
	path := "/cases/" + caseID
	original := decode[publishedCase](t, f.api(http.MethodGet, path, nil, reporter.access, ""), http.StatusOK)
	assignment := assertPrivateAssignmentResponse(t, f.assignmentCommand(path+"/claim", nil, responder.access, newID(t), 1),
		original, responder.id, 2)
	chat := caseMessageFixture{caseTestFixture: f.caseTestFixture, item: original, assignment: assignment, path: path}
	job := chat.queueMessageNotice(t, responder)
	f.assertNoticeJob(t, job, "pending", 0, 0)
	// Capture the durable state left by an interrupted claim using the real claim
	// function. Move only this synthetic lease through its normal expiry boundary.
	f.claimNotice(t, job)
	f.assertNoticeJob(t, job, "leased", 1, 0)
	f.expireNoticeLease(t, job)
	t.Log("Worker stopped: API liveness 200, readiness 503 with worker unavailable, public reads 200, claim 200 and message 201; one expired attempt prepared without an inbox effect")
}

func (f pilotFailureFixture) replayCommittedDelivery(t *testing.T) {
	t.Helper()
	f.assertLive(t, pilotAPI)
	f.assertLive(t, pilotWorker)
	f.assertReadiness(t, pilotAPI, "ready", "ready")
	f.assertReadiness(t, pilotWorker, "ready", "")
	f.assertPublicReads(t, "accepted")
	job := f.messageJob(t)
	f.assertNoticeJob(t, job, "done", 2, 1)
	first := f.checkMessageInbox(t, job)
	// Replay an acknowledged job on the same event. The worker must preserve the
	// original entry if it receives the work again after recovery.
	f.exec(t, `UPDATE public.outbox_jobs SET status = 'pending', available_at = statement_timestamp() WHERE id = $1`, job)
	f.awaitDelivery(t, job, 3)
	if f.checkMessageInbox(t, job) != first {
		t.Fatal("replay replaced the committed inbox entry")
	}
	t.Log("PostGIS restored: API and worker liveness/readiness 200, public reads 200, durable inbox present; replay finished on attempt 3 with the same single entry")
}

func (f pilotFailureFixture) checkDisabledFeatures(t *testing.T) {
	t.Helper()
	f.readSettings(t, false)
	caseID := f.assertPublicReads(t, "accepted")
	reporter := f.reporterSession(t)
	before := f.caseTableCounts(t)
	body := f.publication(t)
	wantError(t, f.createCase(body, reporter.access, newID(t)), http.StatusForbidden, "SERVICE_READ_ONLY")
	if f.caseTableCounts(t) != before {
		t.Fatal("disabled publishing created persistent case artifacts")
	}
	wantError(t, f.api(http.MethodPost, "/geo/search", map[string]string{
		"query": "DEMO location", "region_id": f.regionID, "locale": "en",
	}, reporter.access, ""), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
	f.api(http.MethodPost, "/geo/validate", map[string]any{
		"point": geo.Point{Lat: body.Location.Lat, Lon: body.Location.Lon}, "region_id": f.regionID,
	}, "", "").want(t, http.StatusOK)
	f.api(http.MethodPost, "/cases/"+caseID+"/uploads", nil, reporter.access, newID(t)).want(t, http.StatusNotFound)
	f.api(http.MethodGet, "/support/config", nil, "", "").want(t, http.StatusNotFound)

	follower, access := f.reporter(t)
	path := "/cases/" + caseID + "/follow"
	assertFollowUpNoContent(t, f.api(http.MethodPost, path, nil, access, newID(t)))
	f.assertFollowUpFacts(t, caseID, follower, followUpFacts{Source: "direct"})
	assertFollowUpNoContent(t, f.api(http.MethodDelete, path, nil, access, ""))
	f.assertFollowUpFacts(t, caseID, follower, followUpFacts{})
	t.Log("Read-only: all five flags false, publication 403 SERVICE_READ_ONLY without writes, uploads/support routes 404, geocoding 503 PROVIDER_UNAVAILABLE, manual validation/public reads 200, follow/unfollow 204")
}

func (f *pilotFailureFixture) readSettings(t *testing.T, reports bool) {
	t.Helper()
	settings := decode[struct {
		Terms    string          `json:"terms_version"`
		Privacy  string          `json:"privacy_version"`
		UGCRules string          `json:"ugc_rules_version"`
		Mode     string          `json:"service_mode"`
		Message  *string         `json:"service_message_key"`
		Regions  []string        `json:"enabled_region_ids"`
		Flags    map[string]bool `json:"flags"`
	}](t, f.api(http.MethodGet, "/config", nil, "", ""), http.StatusOK)
	f.terms, f.privacy, f.ugcRules = settings.Terms, settings.Privacy, settings.UGCRules
	if f.terms == "" || f.privacy == "" || f.ugcRules == "" || !slices.Contains(settings.Regions, f.regionID) {
		t.Fatal("public config lost the active region or policy versions")
	}
	if reports && (settings.Mode != "normal" || settings.Message != nil) ||
		!reports && (settings.Mode != "read_only" || settings.Message == nil || *settings.Message != "service.read_only") {
		t.Fatal("public config did not reflect the reporting mode")
	}
	for flag, want := range map[string]bool{
		"reports_enabled": reports, "media_upload_enabled": false, "support_one_time_enabled": false,
		"support_monthly_enabled": false, "geocoding_enabled": false,
	} {
		if got, present := settings.Flags[flag]; !present || got != want {
			t.Fatalf("public config flag %s should be %t", flag, want)
		}
	}
}

func (f pilotFailureFixture) reporterSession(t *testing.T) responderActor {
	t.Helper()
	access, err := os.ReadFile(pilotAccessFile)
	if err != nil || len(access) == 0 {
		t.Fatal("could not recover the disposable reporter session")
	}
	me := decode[profile](t, f.api(http.MethodGet, "/me", nil, string(access), ""), http.StatusOK)
	return responderActor{id: me.ID, access: string(access)}
}

func (f pilotFailureFixture) assertPublicReads(t *testing.T, status string) string {
	t.Helper()
	var caseID string
	var lat, lon float64
	if err := f.db.QueryRow(f.ctx, `SELECT c.id, ST_Y(l.public_position::geometry), ST_X(l.public_position::geometry)
		FROM public.cases c JOIN public.case_locations l ON l.case_id = c.id WHERE c.client_request_id = $1`, pilotDraft).
		Scan(&caseID, &lat, &lon); err != nil {
		t.Fatal("could not find the persisted public case and its approximate point")
	}
	f.api(http.MethodGet, "/regions", nil, "", "").want(t, http.StatusOK)
	f.api(http.MethodGet, "/regional-contacts?region_id="+f.regionID, nil, "", "").want(t, http.StatusOK)
	page := decode[casePage[caseObject]](t, f.api(http.MethodGet, "/cases?region_id="+f.regionID, nil, "", ""), http.StatusOK)
	if len(page.Items) != 1 || page.Next != nil {
		t.Fatal("public list lost the disposable case or returned unexpected items")
	}
	detail := decode[caseObject](t, f.api(http.MethodGet, "/cases/"+caseID, nil, "", ""), http.StatusOK)
	for _, item := range []caseObject{page.Items[0], detail} {
		assertCaseFields(t, item, "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district")
		var point geo.Point
		if caseString(item, "id") != caseID || caseString(item, "status") != status ||
			json.Unmarshal(item["approximate_point"], &point) != nil || point != (geo.Point{Lat: lat, Lon: lon}) {
			t.Fatal("public reads lost the case, its status or its approximate point")
		}
	}
	return caseID
}

func (f pilotFailureFixture) assertLive(t *testing.T, base string) {
	t.Helper()
	result := decode[struct{ Status string }](t, f.request(http.MethodGet, base+"/healthz", nil, nil), http.StatusOK)
	if result.Status != "ok" {
		t.Fatal("liveness did not report a running process")
	}
}

func (f pilotFailureFixture) assertReadiness(t *testing.T, base, database, worker string) {
	t.Helper()
	status, httpStatus := "ready", http.StatusOK
	if database == "unavailable" || worker == "unavailable" {
		status, httpStatus = "unavailable", http.StatusServiceUnavailable
	}
	result := decode[struct{ Status, Database, Worker string }](t, f.request(http.MethodGet, base+"/readyz", nil, nil), httpStatus)
	if result.Status != status || result.Database != database || result.Worker != worker {
		t.Fatalf("readiness reported status=%s database=%s worker=%s", result.Status, result.Database, result.Worker)
	}
}

func (f pilotFailureFixture) messageJob(t *testing.T) string {
	t.Helper()
	var job string
	if err := f.db.QueryRow(f.ctx, `SELECT j.id FROM public.outbox_jobs j
		JOIN public.case_events e ON e.id = j.event_id JOIN public.cases c ON c.id = e.case_id
		WHERE j.kind = 'case_message' AND c.client_request_id = $1`, pilotDraft).Scan(&job); err != nil {
		t.Fatal("could not find the durable message notification job")
	}
	return job
}

func (f pilotFailureFixture) awaitDelivery(t *testing.T, job string, attempts int) {
	t.Helper()
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		var status string
		var actualAttempts int
		if err := f.db.QueryRow(f.ctx, `SELECT status, attempts FROM public.outbox_jobs WHERE id = $1`, job).
			Scan(&status, &actualAttempts); err != nil {
			t.Fatal("could not read worker progress")
		}
		if status == "done" && actualAttempts == attempts {
			f.assertNoticeJob(t, job, "done", attempts, 1)
			return
		}
		select {
		case <-deadline.C:
			t.Fatalf("delivery needed attempt %d within 15s, received %s at attempt %d", attempts, status, actualAttempts)
		case <-tick.C:
		}
	}
}

func (f pilotFailureFixture) checkMessageInbox(t *testing.T, job string) string {
	t.Helper()
	var recipientID, caseID string
	if err := f.db.QueryRow(f.ctx, `SELECT a.id, c.id FROM public.cases c
		JOIN public.identity_accounts a ON a.id = c.author_id WHERE c.client_request_id = $1`, pilotDraft).
		Scan(&recipientID, &caseID); err != nil {
		t.Fatal("could not locate the recipient and its case")
	}
	reporter := f.reporterSession(t)
	id := f.noticeID(t, job, recipientID)
	page := decode[inboxPage](t, f.inbox(reporter.access, ""), http.StatusOK)
	var matches int
	for _, item := range page.Items {
		if item.Type == "case_message_received" {
			if item.ID != id {
				t.Fatal("message inbox contained an unexpected second entry")
			}
			assertInboxCase(t, item, "case_message_received", caseID)
			matches++
		}
	}
	if matches != 1 {
		t.Fatalf("wanted one message inbox entry, received %d", matches)
	}
	return id
}
