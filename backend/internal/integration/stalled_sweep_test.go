package integration

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	fixtureUrgentStallWindow   = 19 * time.Minute
	fixtureStandardStallWindow = 71 * time.Minute
)

type stalledFixture struct {
	caseTestFixture
	reporterID, responderID string
	now                     time.Time
}

type stalledSeed struct {
	id, region, reporter        string
	urgency, status, visibility string
	updated                     time.Time
	assignment                  string
}

func newStalledFixture(t *testing.T) stalledFixture {
	t.Helper()
	f := newCaseTestFixture(t, true)
	reporterID, _ := f.reporter(t)
	responderID, _ := f.reporter(t)
	var now time.Time
	if err := f.db.QueryRow(f.ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		t.Fatalf("could not anchor fixture to database clock: %v", err)
	}
	return stalledFixture{f, reporterID, responderID, now}
}

func (f stalledFixture) seed(t *testing.T, age time.Duration, change func(*stalledSeed)) stalledSeed {
	t.Helper()
	s := stalledSeed{id: newID(t), region: f.regionID, reporter: f.reporterID, urgency: "urgent", status: "accepted", visibility: "listed", updated: f.now.Add(-age), assignment: "active"}
	if change != nil {
		change(&s)
	}
	// These purpose-built synthetic rows isolate SQL qualifications; this is
	// not a test of legal application transitions or geographic matching.
	f.exec(t, `INSERT INTO public.cases
   (id, author_id, client_request_id, create_digest, ugc_rules_version, region_id, animal_type, situation,
    observations, urgency, status, visibility, version, dispatch_generation, observed_at, created_at, updated_at)
  VALUES ($1,$2,gen_random_uuid(),decode(repeat('00',32),'hex'),$3,$4,'dog','injured',
    ARRAY[]::text[],$5,$6,$7,7,3,$8::timestamptz-interval '1 day',$8::timestamptz-interval '1 day',$8)`,
		s.id, s.reporter, f.ugcRules, s.region, s.urgency, s.status, s.visibility, s.updated)
	if s.assignment != "" {
		f.exec(t, `INSERT INTO public.case_assignments (case_id,responder_id,started_at,ended_at,end_reason)
   VALUES ($1,$2,$3::timestamptz-interval '1 hour',CASE WHEN $4='ended' THEN $3::timestamptz END,
      CASE WHEN $4='ended' THEN 'synthetic' END)`, s.id, f.responderID, s.updated, s.assignment)
	}
	return s
}

func (f stalledFixture) otherRegion(t *testing.T, enabled bool) string {
	t.Helper()
	id := newID(t)
	f.exec(t, `INSERT INTO public.service_regions (id,name,polygon,enabled,timezone,locale,policy_config)
  SELECT $1,'DEMO stalled fixture',polygon,$2,timezone,locale,policy_config FROM public.service_regions WHERE id=$3`, id, enabled, f.regionID)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(f.ctx), 5*time.Second)
		defer cancel()
		cleanup := f.fixture
		cleanup.ctx = ctx
		cleanup.exec(t, "UPDATE public.service_regions SET enabled=false WHERE id=$1", id)
	})
	return id
}

func (f stalledFixture) sweep(t *testing.T) error {
	t.Helper()
	worker := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker())
	worker.Thresholds = notifications.ResponseThresholds{Urgent: fixtureUrgentStallWindow, Standard: fixtureStandardStallWindow}
	return worker.Stalled(t.Context())
}

func (f stalledFixture) requireSweep(t *testing.T) {
	t.Helper()
	if err := f.sweep(t); err != nil {
		t.Fatalf("stalled sweep failed: %v", err)
	}
}

func (f stalledFixture) assertStalled(t *testing.T, s stalledSeed, want bool) {
	t.Helper()
	window := fixtureUrgentStallWindow
	if s.urgency != "urgent" {
		window = fixtureStandardStallWindow
	}
	var tasks, correct, events, staffEvents, notices, jobs int
	if err := f.db.QueryRow(f.ctx, `SELECT
  (SELECT count(*) FROM public.operator_tasks t WHERE t.case_id=$1 AND t.kind='stalled'
   AND t.dispatch_generation=3 AND t.activity_version=7 AND t.resolved_at IS NULL),
  (SELECT count(*) FROM public.operator_tasks t WHERE t.case_id=$1 AND t.kind='stalled'
   AND t.dispatch_generation=3 AND t.activity_version=7 AND t.resolved_at IS NULL AND t.due_at=$2 AND t.region_id=$3),
  (SELECT count(*) FROM public.case_events e WHERE e.case_id=$1 AND e.type='stalled'),
  (SELECT count(*) FROM public.case_events e WHERE e.case_id=$1 AND e.type='stalled' AND e.visibility_class='staff'),
  (SELECT count(*) FROM public.in_app_notifications n WHERE n.case_id=$1),
  (SELECT count(*) FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id WHERE e.case_id=$1)`,
		s.id, s.updated.Add(window), s.region).Scan(&tasks, &correct, &events, &staffEvents, &notices, &jobs); err != nil {
		t.Fatalf("could not inspect physical stalled effects: %v", err)
	}
	wantCount := 0
	if want {
		wantCount = 1
	}
	if tasks != wantCount || correct != wantCount || events != wantCount || staffEvents != wantCount || notices != 0 || jobs != 0 {
		t.Fatalf("case %s (%s/%s/%s): current tasks=%d exact=%d events=%d staff=%d inbox=%d jobs=%d, want %d task/event", s.id, s.urgency, s.status, s.visibility, tasks, correct, events, staffEvents, notices, jobs, wantCount)
	}
}

func testStalledSweepSelection(t *testing.T) {
	f := newStalledFixture(t)
	lockedRegion := f.otherRegion(t, true)
	disabledRegion := f.otherRegion(t, false)
	heldReporter, _ := f.reporter(t)
	inactiveReporter, _ := f.reporter(t)
	f.exec(t, "UPDATE public.identity_accounts SET status='suspended' WHERE id=$1", inactiveReporter)
	// Oldest candidates are genuinely locked. Different FK rows isolate
	// each SKIP LOCKED branch without blocking the positive control cohort.
	heldCase := f.seed(t, 3*time.Hour, nil)
	heldRegionCase := f.seed(t, 3*time.Hour, func(s *stalledSeed) { s.region = lockedRegion })
	heldReporterCase := f.seed(t, 3*time.Hour, func(s *stalledSeed) { s.reporter = heldReporter })
	held := []stalledSeed{heldCase, heldRegionCase, heldReporterCase}
	var tied []stalledSeed
	for range 16 {
		tied = append(tied, f.seed(t, 2*time.Hour, nil))
	}
	slices.SortFunc(tied, func(a, b stalledSeed) int {
		switch {
		case a.id < b.id:
			return -1
		case a.id > b.id:
			return 1
		default:
			return 0
		}
	})
	oldest := f.seed(t, 150*time.Minute, func(s *stalledSeed) { s.status = "in_progress"; s.visibility = "restricted" })
	f.exec(t, `INSERT INTO public.operator_tasks (region_id,case_id,kind,dispatch_generation,activity_version,resolved_at)
  VALUES ($1,$2,'stalled',3,6,statement_timestamp()),($1,$2,'stalled',2,7,statement_timestamp())`, oldest.region, oldest.id)
	urgent := f.seed(t, 21*time.Minute, nil)
	standard := f.seed(t, 73*time.Minute, func(s *stalledSeed) { s.urgency = "standard" })
	unknown := f.seed(t, 73*time.Minute, func(s *stalledSeed) { s.urgency = "unknown" })
	excluded := []stalledSeed{
		f.seed(t, 17*time.Minute, nil),
		f.seed(t, 69*time.Minute, func(s *stalledSeed) { s.urgency = "standard" }),
		f.seed(t, 69*time.Minute, func(s *stalledSeed) { s.urgency = "unknown" }),
		f.seed(t, 4*time.Hour, func(s *stalledSeed) { s.status = "open" }),
		f.seed(t, 4*time.Hour, func(s *stalledSeed) { s.visibility = "hidden" }),
		f.seed(t, 4*time.Hour, func(s *stalledSeed) { s.assignment = "ended" }),
		f.seed(t, 4*time.Hour, func(s *stalledSeed) { s.assignment = "" }),
		f.seed(t, 4*time.Hour, func(s *stalledSeed) { s.region = disabledRegion }),
		f.seed(t, 4*time.Hour, func(s *stalledSeed) { s.reporter = inactiveReporter }),
	}
	resolved := f.seed(t, 4*time.Hour, nil)
	f.exec(t, `INSERT INTO public.operator_tasks (region_id,case_id,kind,dispatch_generation,activity_version,resolved_at)
  VALUES ($1,$2,'stalled',3,7,statement_timestamp())`, resolved.region, resolved.id)
	excluded = append(excluded, resolved)

	blocker, err := f.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Rollback(context.WithoutCancel(t.Context())) }()
	for _, row := range []struct{ sql, id string }{
		{"SELECT id::text FROM public.cases WHERE id=$1 FOR UPDATE", heldCase.id},
		{"SELECT id::text FROM public.service_regions WHERE id=$1 FOR UPDATE", lockedRegion},
		{"SELECT id::text FROM public.identity_accounts WHERE id=$1 FOR UPDATE", heldReporter},
	} {
		var locked string
		if err := blocker.QueryRow(t.Context(), row.sql, row.id).Scan(&locked); err != nil || locked != row.id {
			t.Fatalf("independent transaction did not acquire the desired fixture lock: %v", err)
		}
	}
	f.requireSweep(t)
	f.assertStalled(t, oldest, true)
	for i, s := range tied {
		f.assertStalled(t, s, i < 15)
	}
	for _, s := range append(held, urgent, standard, unknown) {
		f.assertStalled(t, s, false)
	}
	// The first worker transaction completed while the owner still had all
	// three row locks. There is no sleep-based or elapsed-time inference.
	t.Log("stalled sweep selected the oldest case and fifteen UUID ties while three independent row targets remained locked")
	if err := blocker.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.requireSweep(t)
	f.requireSweep(t)
	for _, s := range append(held, urgent, standard, unknown, tied[15]) {
		f.assertStalled(t, s, true)
	}
	f.assertStalled(t, oldest, true)
	for _, s := range tied[:15] {
		f.assertStalled(t, s, true)
	}
	for _, s := range excluded {
		f.assertStalled(t, s, false)
	}
}

func testStalledSweepRollback(t *testing.T) {
	f := newStalledFixture(t)
	first := f.seed(t, 3*time.Hour, nil)
	last := f.seed(t, 2*time.Hour, nil)
	t.Run("fail the second signal after the first physical effects", func(t *testing.T) {
		f.caseDDL(t, `CREATE FUNCTION public.demo_fail_stalled_second_signal() RETURNS trigger LANGUAGE plpgsql AS $$
   BEGIN
    IF NOT EXISTS (SELECT 1 FROM public.operator_tasks t JOIN public.case_events e ON e.case_id=t.case_id
      WHERE t.case_id=TG_ARGV[0]::uuid AND t.kind='stalled' AND t.dispatch_generation=3 AND t.activity_version=7
        AND e.type='stalled' AND e.visibility_class='staff'
        AND NOT EXISTS (SELECT 1 FROM public.in_app_notifications n WHERE n.event_id=e.id)) THEN
     RAISE EXCEPTION 'DEMO sweep did not observe the previous successful signal';
    END IF;
    RAISE EXCEPTION 'DEMO stalled sweep failed after the previous successful signal';
   END;
   $$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_stalled_second_signal()") })
		f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_fail_stalled_second_signal BEFORE INSERT ON public.case_events
   FOR EACH ROW WHEN (NEW.case_id='%s'::uuid AND NEW.type='stalled')
   EXECUTE FUNCTION public.demo_fail_stalled_second_signal('%s')`, last.id, first.id))
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_stalled_second_signal ON public.case_events") })
		var pgErr *pgconn.PgError
		if err := f.sweep(t); !errors.As(err, &pgErr) || pgErr.Message != "DEMO stalled sweep failed after the previous successful signal" {
			t.Fatalf("expected a witnessed later write failure, got %v", err)
		}
		f.assertStalled(t, first, false)
		f.assertStalled(t, last, false)
	})
	f.requireSweep(t)
	f.requireSweep(t)
	f.assertStalled(t, first, true)
	f.assertStalled(t, last, true)
}
