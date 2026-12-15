package integration

import "testing"

type taskResolutionEffects struct {
	resolvedAt, caseStatus, caseUpdatedAt, responseState string
	caseVersion                                          int64
	dispatchGeneration, events, jobs, inbox, tasks       int
	receipts, audits                                     int
}

func (f caseTestFixture) readTaskResolutionEffects(t *testing.T, taskID string) taskResolutionEffects {
	t.Helper()
	var out taskResolutionEffects
	err := f.db.QueryRow(f.ctx, `SELECT coalesce(task.resolved_at::text,''),c.status,c.updated_at::text,c.version,c.dispatch_generation,
		coalesce((SELECT response_state FROM public.case_response_observations WHERE case_id=c.id),''),
		(SELECT count(*) FROM public.case_events WHERE case_id=c.id),
		(SELECT count(*) FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id WHERE e.case_id=c.id),
		(SELECT count(*) FROM public.in_app_notifications WHERE case_id=c.id),
		(SELECT count(*) FROM public.operator_tasks WHERE case_id=c.id),
		(SELECT count(*) FROM public.staff_directory_requests WHERE result_id=task.id AND operation='resolve_task'),
		(SELECT count(*) FROM public.staff_audit_events WHERE target_id=task.id AND target_type='operator_task' AND action='resolve_task')
		FROM public.operator_tasks task JOIN public.cases c ON c.id=task.case_id WHERE task.id=$1`, taskID).
		Scan(&out.resolvedAt, &out.caseStatus, &out.caseUpdatedAt, &out.caseVersion, &out.dispatchGeneration,
			&out.responseState, &out.events, &out.jobs, &out.inbox, &out.tasks, &out.receipts, &out.audits)
	if err != nil {
		t.Fatalf("could not inspect synthetic operator task resolution: %v", err)
	}
	return out
}

func (f caseTestFixture) failLateTaskResolutionAudit(t *testing.T) {
	t.Helper()
	// Fail only after both the real task and its same-transaction receipt have been written.
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_task_resolution_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.operator_tasks task
				JOIN public.staff_directory_requests q ON q.result_id=task.id AND q.actor_id=NEW.actor_id
				WHERE task.id=NEW.target_id AND task.region_id=NEW.region_id AND task.kind='no_candidates'
				  AND task.resolved_at IS NOT NULL AND q.operation='resolve_task'
			) THEN
				RAISE EXCEPTION 'DEMO late task resolution audit failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_task_resolution_audit()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_task_resolution_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN (NEW.action='resolve_task' AND NEW.target_type='operator_task'
		                   AND NEW.reason='Checked synthetic operator work')
		EXECUTE FUNCTION public.demo_fail_task_resolution_audit()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_task_resolution_audit ON public.staff_audit_events") })
}
