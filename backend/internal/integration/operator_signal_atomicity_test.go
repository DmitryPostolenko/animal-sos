package integration

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func (f caseTestFixture) operatorSignalRows(t *testing.T, caseID, kind string) string {
	t.Helper()
	return (caseMessageFixture{caseTestFixture: f}).erasurePushSnapshot(t, `SELECT jsonb_build_array(
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(t),t.xmin::text) ORDER BY id)
			FROM public.operator_tasks t WHERE case_id=$1 AND kind=$2),
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(e),e.xmin::text) ORDER BY id)
			FROM public.case_events e WHERE case_id=$1 AND type=$2),
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(n),n.xmin::text) ORDER BY id)
			FROM public.in_app_notifications n WHERE case_id=$1 AND type=$2))::text`, caseID, kind)
}

func testOperatorSignalInboxRollback(t *testing.T) {
	f := newResponseScheduleFixture(t)
	f.processNotice(t, f.lease)
	job := f.assertAfterSchedule(t, f.due)
	f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "paused"}, f.candidate.access, newID(t)).want(t, http.StatusOK)
	waiting := f.assertResponseObservation(t, f.item.ID, 1, "waiting_for_acceptance", &f.due)
	lease := f.claimNotice(t, job)
	original := f.snapshotJob(t, job)
	before := f.operatorSignalRows(t, f.item.ID, "no_candidates")
	if before != "[null, null, null]" {
		t.Fatal("fixture already had an operator signal")
	}
	t.Run("inbox fault sees the event returned by the CTE", func(t *testing.T) {
		sentinel := newID(t)
		f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_signal_event_id() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN NEW.id='%s'; RETURN NEW; END
			$$`, sentinel))
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_signal_event_id()") })
		f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_signal_event_id BEFORE INSERT ON public.case_events
			FOR EACH ROW WHEN (NEW.case_id='%s' AND NEW.type='no_candidates')
			EXECUTE FUNCTION public.demo_signal_event_id()`, f.item.ID))
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_signal_event_id ON public.case_events") })

		// The event trigger changes only a disposable, failing attempt's ID.
		// Compare NEW.event_id with that value, not a SELECT of sibling CTE writes.
		f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_signal_inbox_fault() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF NEW.event_id IS DISTINCT FROM '%s'::uuid OR NEW.recipient_id IS DISTINCT FROM '%s'::uuid OR NOT EXISTS(
					SELECT 1 FROM public.case_response_observations WHERE case_id=NEW.case_id
					AND dispatch_generation=1 AND response_state='no_candidates' AND due_at='%s'::timestamptz)
				THEN RAISE EXCEPTION 'DEMO unexpected reporter signal at inbox boundary'; END IF;
				RAISE EXCEPTION 'DEMO reporter inbox rejected the CTE event';
			END
			$$`, sentinel, f.reporter.id, f.due.Format("2006-01-02T15:04:05.999999999Z07:00")))
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_signal_inbox_fault()") })
		f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_signal_inbox_fault BEFORE INSERT ON public.in_app_notifications
			FOR EACH ROW WHEN (NEW.case_id='%s' AND NEW.type='no_candidates')
			EXECUTE FUNCTION public.demo_signal_inbox_fault()`, f.item.ID))
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_signal_inbox_fault ON public.in_app_notifications") })
		err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Deliver(f.ctx, lease)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Message != "DEMO reporter inbox rejected the CTE event" {
			t.Fatalf("expected the exact returned-event inbox failure: %v", err)
		}
		if f.operatorSignalRows(t, f.item.ID, "no_candidates") != before ||
			f.snapshotJob(t, job) != original || f.assertResponseObservation(t, f.item.ID, 1, "waiting_for_acceptance", &f.due) != waiting {
			t.Fatal("inbox failure did not restore signal effects, observation and the live lease")
		}
	})
	// Deliver with the same token, not Process, which would claim a new one.
	f.processNotice(t, lease)
	f.assertNoticeJob(t, job, "done", 1, 1)
	version := f.assertResponseObservation(t, f.item.ID, 1, "no_candidates", &f.due)
	f.assertOperatorSignal(t, f.item.ID, f.reporter, "no_candidates")
	assertCleanupDB(t, f.caseTestFixture, "retry did not create exactly one linked task, event and private inbox",
		`SELECT COUNT(*)=1 AND bool_and(e.visibility_class='staff' AND t.due_at=$3 AND e.created_at=t.created_at)
		FROM public.operator_tasks t JOIN public.case_events e ON e.case_id=t.case_id AND e.type=t.kind
		JOIN public.in_app_notifications n ON n.event_id=e.id AND n.case_id=e.case_id AND n.type=e.type
		WHERE t.case_id=$1 AND t.kind='no_candidates' AND n.recipient_id=$2
		AND t.dispatch_generation=1 AND t.activity_version=0`, f.item.ID, f.reporter.id, f.due)
	committed, done := f.operatorSignalRows(t, f.item.ID, "no_candidates"), f.snapshotJob(t, job)
	f.processNotice(t, lease)
	if f.operatorSignalRows(t, f.item.ID, "no_candidates") != committed || f.snapshotJob(t, job) != done ||
		f.assertResponseObservation(t, f.item.ID, 1, "no_candidates", &f.due) != version {
		t.Fatal("spent lease rewrote committed signal or observation")
	}
}

func testOperatorSignalTaskConflict(t *testing.T) {
	f := newResponseScheduleFixture(t)
	f.processNotice(t, f.lease)
	job := f.assertAfterSchedule(t, f.due)
	beforeObservation := f.assertResponseObservation(t, f.item.ID, 1, "waiting_for_acceptance", &f.due)
	// An already-visible task would be caught by the earlier job fence.
	// Seed the competing key inside the outer BEFORE trigger, after that
	// read and before PostgreSQL's actual conflict check.
	existing := newID(t)
	if f.operatorSignalRows(t, f.item.ID, "no_response") != "[null, null, null]" {
		t.Fatal("conflict fixture was already signaled")
	}
	t.Run("conflict after fenced read", func(t *testing.T) {
		f.caseDDL(t, "CREATE SEQUENCE public.demo_signal_task_conflict")
		t.Cleanup(func() { f.caseDDL(t, "DROP SEQUENCE public.demo_signal_task_conflict") })
		f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_signal_task_conflict() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF pg_trigger_depth() = 1 THEN
				PERFORM nextval('public.demo_signal_task_conflict');
				INSERT INTO public.operator_tasks(id,region_id,case_id,kind,dispatch_generation,activity_version,due_at)
				VALUES ('%s',NEW.region_id,NEW.case_id,NEW.kind,NEW.dispatch_generation,NEW.activity_version,
					TIMESTAMPTZ '2001-01-01 00:00:00+00');
			END IF;
			RETURN NEW;
		END
		$$`, existing))
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_signal_task_conflict()") })
		f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_signal_task_conflict BEFORE INSERT ON public.operator_tasks
		FOR EACH ROW WHEN (NEW.case_id='%s' AND NEW.kind='no_response' AND NEW.dispatch_generation=1 AND NEW.activity_version=0)
		EXECUTE FUNCTION public.demo_signal_task_conflict()`, f.item.ID))
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_signal_task_conflict ON public.operator_tasks") })
		lease := f.claimNotice(t, job)
		f.processNotice(t, lease)
		f.assertNoticeJob(t, job, "done", 1, 1)
		assertCleanupDB(t, f.caseTestFixture, "delivery did not actually attempt the conflicting task key",
			"SELECT last_value=1 AND is_called FROM public.demo_signal_task_conflict")
		assertCleanupDB(t, f.caseTestFixture, "conflicting task did not preserve the seeded row and suppress both derived rows",
			`SELECT (SELECT count(*)=1 AND bool_and(id=$2 AND due_at=TIMESTAMPTZ '2001-01-01 00:00:00+00')
			FROM public.operator_tasks WHERE case_id=$1 AND kind='no_response')
		AND NOT EXISTS(SELECT 1 FROM public.case_events WHERE case_id=$1 AND type='no_response')
		AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE case_id=$1 AND type='no_response')`, f.item.ID, existing)
		if f.assertResponseObservation(t, f.item.ID, 1, "waiting_for_acceptance", &f.due) != beforeObservation {
			t.Fatal("conflicting retained-candidate signal rewrote the observation")
		}
		assertInbox(t, f.inbox(f.reporter.access, ""))
	})
}
