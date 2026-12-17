package integration

import (
	"errors"
	"fmt"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func (f responseScheduleFixture) dispatchEffects(t *testing.T, caseID, originalEvent string) string {
	t.Helper()
	var result string
	if err := f.db.QueryRow(f.ctx, `SELECT jsonb_build_array(
   (SELECT jsonb_agg(jsonb_build_array(to_jsonb(o),o.xmin::text)) FROM public.case_response_observations o WHERE o.case_id=$1),
   (SELECT jsonb_agg(jsonb_build_array(to_jsonb(t),t.xmin::text) ORDER BY t.id) FROM public.operator_tasks t WHERE t.case_id=$1),
   (SELECT jsonb_agg(jsonb_build_array(to_jsonb(e),e.xmin::text) ORDER BY e.id) FROM public.case_events e WHERE e.case_id=$1),
   (SELECT jsonb_agg(jsonb_build_array(to_jsonb(n),n.xmin::text) ORDER BY n.id) FROM public.in_app_notifications n WHERE n.case_id=$1),
   (SELECT jsonb_agg(jsonb_build_array(to_jsonb(j),j.xmin::text) ORDER BY j.id) FROM public.outbox_jobs j WHERE j.event_id=$2 AND j.kind='evaluate_case_response')
  )::text`, caseID, originalEvent).Scan(&result); err != nil {
		t.Fatalf("could not inspect current dispatch effects: %v", err)
	}
	return result
}

func testEmptyDispatchRollback(t *testing.T) {
	f := newResponseScheduleFixture(t)
	f.processNotice(t, f.lease)
	f.assertAfterSchedule(t, f.due)
	positiveSnapshot := f.dispatchEffects(t, f.item.ID, f.lease.EventID.String())
	reporterID, access := f.caseTestFixture.reporter(t)
	owner := responderActor{id: reporterID, access: access}
	cmd := f.publication(t)
	cmd.Animal, cmd.Observations = "bird", []string{}
	target := f.publishForResponse(t, owner, cmd)
	job := f.dispatchNotice(t, target.ID, "created", 1)
	lease := f.claimNotice(t, job)
	event := lease.EventID.String()
	leased := f.snapshotJob(t, job)
	before := f.dispatchEffects(t, target.ID, event)
	f.assertNoticeJob(t, job, "leased", 1, 0)
	f.assertCaseResponse(t, target.ID, access, "open", "not_evaluated")
	t.Run("fail DONE after all immediate effects", func(t *testing.T) {
		f.caseDDL(t, `CREATE FUNCTION public.demo_fail_empty_dispatch_ack() RETURNS trigger LANGUAGE plpgsql AS $$
   BEGIN
    IF NOT EXISTS (
     SELECT 1 FROM public.case_events source
     JOIN public.case_response_observations o ON o.case_id=source.case_id
     JOIN public.operator_tasks task ON task.case_id=source.case_id
     JOIN public.case_events signal ON signal.case_id=source.case_id
     JOIN public.in_app_notifications notice ON notice.event_id=signal.id
     WHERE source.id=OLD.event_id AND o.dispatch_generation=OLD.dispatch_generation
       AND o.response_state='no_candidates' AND o.due_at IS NULL
       AND task.kind=o.response_state AND task.dispatch_generation=o.dispatch_generation AND task.due_at=source.created_at
       AND signal.type=task.kind AND signal.visibility_class='staff'
       AND notice.case_id=source.case_id AND notice.recipient_id=TG_ARGV[0]::uuid AND notice.type=task.kind
       AND NOT EXISTS (SELECT 1 FROM public.in_app_notifications n WHERE n.event_id=source.id)
       AND NOT EXISTS (SELECT 1 FROM public.outbox_jobs j WHERE j.event_id=source.id AND j.kind='evaluate_case_response')
    ) THEN
     RAISE EXCEPTION 'DEMO empty dispatch acknowledgement missed exact immediate effects';
    END IF;
    RAISE EXCEPTION 'DEMO empty dispatch acknowledgement failed after all immediate effects';
   END;
   $$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_empty_dispatch_ack()") })
		f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_fail_empty_dispatch_ack BEFORE UPDATE OF status ON public.outbox_jobs
   FOR EACH ROW WHEN (OLD.id='%s'::uuid AND NEW.status='done') EXECUTE FUNCTION public.demo_fail_empty_dispatch_ack('%s')`, job, reporterID))
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_empty_dispatch_ack ON public.outbox_jobs") })
		err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Deliver(f.ctx, lease)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Message != "DEMO empty dispatch acknowledgement failed after all immediate effects" {
			t.Fatalf("expected witnessed late acknowledgement failure: %v", err)
		}
		if f.snapshotJob(t, job) != leased || f.dispatchEffects(t, target.ID, event) != before ||
			f.dispatchEffects(t, f.item.ID, f.lease.EventID.String()) != positiveSnapshot {
			t.Fatal("late acknowledgement left target effects, lost the lease or changed the other case")
		}
		assertInbox(t, f.inbox(access, ""))
	})
	f.processNotice(t, lease)
	f.assertNoticeJob(t, job, "done", 1, 0)
	f.assertCaseResponse(t, target.ID, access, "open", "no_candidates")
	f.assertResponseObservation(t, target.ID, 1, "no_candidates", nil)
	f.assertOperatorSignal(t, target.ID, owner, "no_candidates")
	var exact bool
	if err := f.db.QueryRow(f.ctx, `SELECT EXISTS(
  SELECT 1 FROM public.operator_tasks t JOIN public.case_events e ON e.case_id=t.case_id
  WHERE e.id=$1 AND t.kind='no_candidates' AND t.dispatch_generation=1 AND t.due_at=e.created_at)
  AND NOT EXISTS (SELECT 1 FROM public.outbox_jobs WHERE event_id=$1 AND kind='evaluate_case_response')`, event).Scan(&exact); err != nil || !exact {
		t.Fatalf("retry changed the source time or created a response job: %v", err)
	}
	committed := f.dispatchEffects(t, target.ID, event)
	completedJob := f.snapshotJob(t, job)
	f.processNotice(t, lease)
	if f.snapshotJob(t, job) != completedJob {
		t.Fatal("spent token touched the completed job")
	}
	f.exec(t, "UPDATE public.outbox_jobs SET status='pending', attempts=0 WHERE id=$1", job)
	f.deliverNotice(t, job)
	f.assertNoticeJob(t, job, "done", 1, 0)
	if f.dispatchEffects(t, target.ID, event) != committed || f.dispatchEffects(t, f.item.ID, f.lease.EventID.String()) != positiveSnapshot {
		t.Fatal("restored evaluated dispatch rewrote target effects or changed the other case")
	}
}
