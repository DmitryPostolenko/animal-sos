package integration

import "testing"

type accountSuspensionEffects struct {
	accountStatus, region, familyID, revokedAt, caseStatus, assignmentEndedAt, releaseReason string
	version                                                                                  int64
	releases, releaseJobs, handoffs, journal, receipts, audits                               int
}

func (f caseMessageFixture) readAccountSuspensionEffects(t *testing.T) accountSuspensionEffects {
	t.Helper()
	var out accountSuspensionEffects
	err := f.db.QueryRow(f.ctx, `SELECT u.status,coalesce(u.suspension_region_id::text,''),family.id,
		coalesce(family.revoked_at::text,''),c.status,c.version,coalesce(a.ended_at::text,''),coalesce(a.end_reason,''),
		(SELECT count(*) FROM public.case_events WHERE case_id=c.id AND assignment_id=a.id AND type='assignment_released'),
		(SELECT count(*) FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id
		 WHERE e.case_id=c.id AND e.assignment_id=a.id AND e.type='assignment_released'
		   AND j.kind IN ('case_assignment_released','evaluate_case_dispatch')),
		(SELECT count(*) FROM public.operator_tasks WHERE case_id=c.id AND kind='assignment_handoff'),
		(SELECT count(*) FROM public.privacy_journal_entries WHERE target_id=family.id AND kind='revoke_mobile_family'),
		(SELECT count(*) FROM public.staff_directory_requests WHERE result_id=u.id AND operation='moderate_account'),
		(SELECT count(*) FROM public.staff_audit_events WHERE target_id=u.id AND target_type='user' AND action='change_status')
		FROM public.identity_accounts u JOIN public.identity_families family ON family.account_id=u.id
		JOIN public.cases c ON c.author_id=u.id AND c.id=$2
		JOIN public.case_assignments a ON a.case_id=c.id AND a.id=$3
		WHERE u.id=$1`, f.reporter.id, f.item.ID, f.assignment).
		Scan(&out.accountStatus, &out.region, &out.familyID, &out.revokedAt, &out.caseStatus, &out.version,
			&out.assignmentEndedAt, &out.releaseReason, &out.releases, &out.releaseJobs, &out.handoffs,
			&out.journal, &out.receipts, &out.audits)
	if err != nil {
		t.Fatalf("could not inspect synthetic account status effects: %v", err)
	}
	return out
}

func (f caseTestFixture) failLateAccountSuspensionAudit(t *testing.T) {
	t.Helper()
	// Fail only after Identity, its revocation trigger, Rescue and the Staff receipt have written.
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_account_suspension_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.identity_accounts u
				JOIN public.identity_families family ON family.account_id=u.id
				JOIN public.privacy_journal_entries journal ON journal.target_id=family.id AND journal.kind='revoke_mobile_family'
				JOIN public.cases c ON c.author_id=u.id
				JOIN public.case_assignments a ON a.case_id=c.id
				JOIN public.case_events released ON released.case_id=c.id AND released.assignment_id=a.id
				JOIN public.operator_tasks task ON task.case_id=c.id AND task.dispatch_generation=c.dispatch_generation
				JOIN public.staff_directory_requests q ON q.result_id=u.id AND q.actor_id=NEW.actor_id
				WHERE u.id=NEW.target_id AND u.status='suspended' AND u.suspension_region_id=NEW.region_id
				  AND family.revoked_at IS NOT NULL AND c.status='open' AND c.version=3
				  AND a.ended_at IS NOT NULL AND a.end_reason='participant_suspended'
				  AND released.type='assignment_released' AND released.actor_id=NEW.actor_id
				  AND task.kind='assignment_handoff' AND task.resolved_at IS NULL
				  AND q.operation='moderate_account'
				  AND (SELECT count(*) FROM public.outbox_jobs j
				       WHERE j.event_id=released.id AND j.kind IN ('case_assignment_released','evaluate_case_dispatch'))=2
			) THEN
				RAISE EXCEPTION 'DEMO late account suspension audit failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_account_suspension_audit()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_account_suspension_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN (NEW.action='change_status' AND NEW.target_type='user' AND NEW.reason='DEMO scoped suspension')
		EXECUTE FUNCTION public.demo_fail_account_suspension_audit()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_account_suspension_audit ON public.staff_audit_events") })
}
