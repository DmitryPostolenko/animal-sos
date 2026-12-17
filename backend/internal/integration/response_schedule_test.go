package integration

import (
	"errors"
	"fmt"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

type responseScheduleFixture struct {
	caseTestFixture
	item                publishedCase
	reporter, candidate responderActor
	lease               notifications.Lease
	due                 time.Time
}

func newResponseScheduleFixture(t *testing.T) responseScheduleFixture {
	t.Helper()
	f := newCaseTestFixture(t, true)
	id, access := f.reporter(t)
	reporter := responderActor{id: id, access: access}
	cmd := f.publication(t)
	candidate := f.newAssignmentResponder(t, cmd.Location)
	item := f.publishForResponse(t, reporter, cmd)
	lease := f.claimNotice(t, f.dispatchNotice(t, item.ID, "created", 1))
	var at time.Time
	if err := f.db.QueryRow(f.ctx, "SELECT created_at FROM public.case_events WHERE id = $1", lease.EventID.String()).Scan(&at); err != nil {
		t.Fatal("could not read the dispatch deadline anchor")
	}
	return responseScheduleFixture{f, item, reporter, candidate, lease, at.Add(15 * time.Minute)}
}

func (f responseScheduleFixture) snapshotJob(t *testing.T, jobID string) string {
	t.Helper()
	var row string
	if err := f.db.QueryRow(f.ctx, "SELECT to_jsonb(j)::text FROM public.outbox_jobs j WHERE id = $1", jobID).Scan(&row); err != nil {
		t.Fatalf("could not snapshot a synthetic outbox job: %v", err)
	}
	return row
}

func (f responseScheduleFixture) assertBeforeSchedule(t *testing.T, expectedChildren int) {
	t.Helper()
	var observations, children int
	if err := f.db.QueryRow(f.ctx, `SELECT
			(SELECT count(*) FROM public.case_response_observations WHERE case_id = $1),
			(SELECT count(*) FROM public.outbox_jobs WHERE event_id = $2 AND kind = 'evaluate_case_response')`,
		f.item.ID, f.lease.EventID.String()).Scan(&observations, &children); err != nil || observations != 0 || children != expectedChildren {
		t.Fatalf("expected no observation and %d response jobs before dispatch: %v", expectedChildren, err)
	}
	f.assertNoticeJob(t, f.lease.ID.String(), "leased", 1, 0)
	f.assertCaseResponse(t, f.item.ID, f.reporter.access, "open", "not_evaluated")
	assertInbox(t, f.inbox(f.candidate.access, ""))
}

func (f responseScheduleFixture) assertAfterSchedule(t *testing.T, wantChildDue time.Time) string {
	t.Helper()
	var jobID, key, status, observedState string
	var childDue, observedDue time.Time
	var attempts, children int
	if err := f.db.QueryRow(f.ctx, `SELECT j.id::text, j.dedup_key, j.available_at, j.status, j.attempts,
			o.response_state, o.due_at, count(*) OVER ()
		FROM public.outbox_jobs j
		JOIN public.case_response_observations o ON o.case_id = $1 AND o.dispatch_generation = j.dispatch_generation
		WHERE j.event_id = $2 AND j.kind = 'evaluate_case_response' AND j.dispatch_generation = 1`,
		f.item.ID, f.lease.EventID.String()).Scan(&jobID, &key, &childDue, &status, &attempts, &observedState, &observedDue, &children); err != nil ||
		children != 1 || key != "evaluate_case_response:"+f.lease.EventID.String() || status != "pending" || attempts != 0 ||
		observedState != "waiting_for_acceptance" || !observedDue.Equal(f.due) || !childDue.Equal(wantChildDue) || !childDue.After(time.Now()) {
		t.Fatalf("expected one pending response job at the exact deadline and one current observation: %v", err)
	}
	f.assertNoticeJob(t, f.lease.ID.String(), "done", 1, 1)
	f.assertCaseResponse(t, f.item.ID, f.reporter.access, "open", "waiting_for_acceptance")
	inbox := assertInbox(t, f.inbox(f.candidate.access, ""), f.noticeID(t, f.lease.ID.String(), f.candidate.id))
	assertInboxCase(t, inbox.Items[0], "eligible_case_opened", f.item.ID)
	if f.operatorTaskCount(t, f.item.ID, "no_response")+f.operatorTaskCount(t, f.item.ID, "no_candidates") != 0 {
		t.Fatal("dispatch emitted an operator task before the deadline")
	}
	return jobID
}

func testResponseScheduleRollback(t *testing.T) {
	f := newResponseScheduleFixture(t)
	f.assertBeforeSchedule(t, 0)
	parent := f.lease.ID.String()
	leased := f.snapshotJob(t, parent)
	t.Run("fail DONE only after all three writes", func(t *testing.T) {
		f.caseDDL(t, `CREATE FUNCTION public.demo_fail_response_ack() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF NOT EXISTS (
					SELECT 1
					FROM public.case_events e
					JOIN public.case_response_observations o ON o.case_id = e.case_id
					JOIN public.outbox_jobs j ON j.event_id = e.id
					JOIN public.in_app_notifications n ON n.event_id = e.id
					WHERE e.id = OLD.event_id AND o.dispatch_generation = OLD.dispatch_generation
						AND o.response_state = 'waiting_for_acceptance' AND o.due_at = e.created_at + interval '15 minutes'
						AND j.kind = 'evaluate_case_response' AND j.dispatch_generation = OLD.dispatch_generation
						AND j.dedup_key = 'evaluate_case_response:' || e.id::text AND j.available_at = o.due_at
						AND j.status = 'pending' AND j.attempts = 0
						AND n.case_id = e.case_id AND n.recipient_id = TG_ARGV[0]::uuid
						AND n.type = 'eligible_case_opened'
				) THEN
					RAISE EXCEPTION 'DEMO response acknowledgement fixture did not see all dispatch writes';
				END IF;
				RAISE EXCEPTION 'DEMO response acknowledgement failed after all dispatch writes';
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_response_ack()") })
		// Parent and recipient IDs come from the synthetic UUIDs generated by this fixture.
		f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_fail_response_ack BEFORE UPDATE OF status ON public.outbox_jobs
			FOR EACH ROW WHEN (OLD.id = '%s'::uuid AND NEW.status = 'done')
			EXECUTE FUNCTION public.demo_fail_response_ack('%s')`, parent, f.candidate.id))
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_response_ack ON public.outbox_jobs") })
		err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Deliver(f.ctx, f.lease)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Message != "DEMO response acknowledgement failed after all dispatch writes" {
			t.Fatalf("expected the witnessed late acknowledgement fault: %v", err)
		}
		f.assertBeforeSchedule(t, 0)
		if f.snapshotJob(t, parent) != leased {
			t.Fatal("rollback changed the original dispatch lease")
		}
	})

	f.processNotice(t, f.lease)
	child := f.assertAfterSchedule(t, f.due)
	completed := f.snapshotJob(t, child)
	f.processNotice(t, f.lease)
	if f.assertAfterSchedule(t, f.due) != child || f.snapshotJob(t, child) != completed {
		t.Fatal("spent dispatch token modified the committed response job")
	}
}

func testResponseScheduleDuplicate(t *testing.T) {
	f := newResponseScheduleFixture(t)
	child := newID(t)
	existingDue := f.due.Add(30 * time.Minute)
	f.exec(t, `INSERT INTO public.outbox_jobs (id, event_id, kind, dedup_key, available_at, dispatch_generation)
		VALUES ($1, $2, 'evaluate_case_response', 'evaluate_case_response:' || $2::uuid::text, $3, 1)`,
		child, f.lease.EventID.String(), existingDue)
	snapshotChild := func() string {
		t.Helper()
		var row string
		if err := f.db.QueryRow(f.ctx, `SELECT jsonb_build_array(to_jsonb(j), j.xmin::text)::text
			FROM public.outbox_jobs j WHERE id=$1`, child).Scan(&row); err != nil {
			t.Fatalf("could not inspect the original deadline job: %v", err)
		}
		return row
	}
	before := snapshotChild()
	f.assertBeforeSchedule(t, 1)

	// A genuine conflict in the Delivery INSERT must still mean "has candidates".
	// It is independent of the already-existing deadline key.
	event, notice := f.lease.EventID.String(), newID(t)
	f.exec(t, `INSERT INTO public.in_app_notifications (id, event_id, recipient_id, type, case_id)
		VALUES ($1, $2, $3, 'eligible_case_opened', $4)`, notice, event, f.candidate.id, f.item.ID)
	snapshotInbox := func() string {
		t.Helper()
		var row string
		if err := f.db.QueryRow(f.ctx, `SELECT jsonb_build_array(to_jsonb(n), n.xmin::text)::text
			FROM public.in_app_notifications n WHERE id=$1`, notice).Scan(&row); err != nil {
			t.Fatalf("could not inspect the original candidate inbox row: %v", err)
		}
		return row
	}
	priorInbox := snapshotInbox()
	f.processNotice(t, f.lease)
	if f.assertAfterSchedule(t, existingDue) != child || snapshotChild() != before || snapshotInbox() != priorInbox {
		t.Fatal("a real dispatch or scheduling conflict replaced an existing row")
	}
	// assertAfterSchedule observed the newly committed waiting state, exact
	// computed due, both existing row IDs, no operator signal and one inbox item.
	t.Log("positive dispatch remained waiting despite real inbox and deadline dedup conflicts")
}
