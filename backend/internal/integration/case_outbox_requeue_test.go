package integration

import (
	"testing"
	"time"
)

type caseOutboxRequeueEffects struct {
	id, eventID, caseID, dedup, kind, status, errorCode, caseStatus string
	leaseToken, leaseUntil                                          string
	availableAt, responseDue                                        time.Time
	jobGeneration, caseGeneration, attempts, audience               int
	receipts, audits                                                int
	isCurrentDispatch                                               bool
}

func (f caseTestFixture) readCaseOutboxRequeueEffects(t *testing.T, job string) caseOutboxRequeueEffects {
	t.Helper()
	var out caseOutboxRequeueEffects
	err := f.db.QueryRow(f.ctx, `SELECT j.id,e.id,c.id,j.dedup_key,j.kind,j.status,
		coalesce(j.last_error_code,''),c.status,coalesce(j.lease_token::text,''),coalesce(j.lease_until::text,''),
		j.available_at,coalesce(o.due_at,TIMESTAMPTZ '2000-01-01 00:00:00+00'),
		coalesce(j.dispatch_generation,0),c.dispatch_generation,j.attempts,
		(SELECT count(*) FROM public.participant_job_audience WHERE job_id=j.id),
		(SELECT count(*) FROM public.staff_directory_requests WHERE result_id=j.id AND operation='requeue_job'),
		(SELECT count(*) FROM public.staff_audit_events WHERE target_id=j.id AND target_type='job' AND action='requeue'),
		EXISTS (SELECT 1 FROM public.current_dispatch_jobs WHERE id=j.id)
		FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id
		JOIN public.cases c ON c.id=e.case_id
		LEFT JOIN public.case_response_observations o ON o.case_id=c.id AND o.dispatch_generation=j.dispatch_generation
		WHERE j.id=$1`, job).
		Scan(&out.id, &out.eventID, &out.caseID, &out.dedup, &out.kind, &out.status, &out.errorCode, &out.caseStatus,
			&out.leaseToken, &out.leaseUntil, &out.availableAt, &out.responseDue, &out.jobGeneration, &out.caseGeneration,
			&out.attempts, &out.audience, &out.receipts, &out.audits, &out.isCurrentDispatch)
	if err != nil {
		t.Fatalf("could not read synthetic case outbox retry effects: %v", err)
	}
	out.availableAt, out.responseDue = out.availableAt.UTC(), out.responseDue.UTC()
	return out
}

func (f caseTestFixture) failLateCaseOutboxRequeueAudit(t *testing.T) {
	t.Helper()
	// Fail only after the response job was reset to its real future deadline and the Staff receipt exists.
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_outbox_requeue_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id
				JOIN public.cases c ON c.id=e.case_id
				JOIN public.case_response_observations o ON o.case_id=c.id AND o.dispatch_generation=j.dispatch_generation
				JOIN public.staff_directory_requests q ON q.result_id=j.id AND q.actor_id=NEW.actor_id
				WHERE j.id=NEW.target_id AND c.region_id=NEW.region_id AND j.kind='evaluate_case_response'
				  AND j.status='pending' AND j.attempts=0 AND j.last_error_code IS NULL
				  AND j.available_at=o.due_at AND o.due_at>clock_timestamp()
				  AND q.operation='requeue_job'
			) THEN
				RAISE EXCEPTION 'DEMO late outbox requeue audit failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_outbox_requeue_audit()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_outbox_requeue_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN (NEW.action='requeue' AND NEW.target_type='job' AND NEW.reason='Checked synthetic operator work')
		EXECUTE FUNCTION public.demo_fail_outbox_requeue_audit()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_outbox_requeue_audit ON public.staff_audit_events") })
}
