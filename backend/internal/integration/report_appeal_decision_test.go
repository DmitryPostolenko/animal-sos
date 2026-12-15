package integration

import (
	"net/http"
	"os"
	"testing"
)

type appealDecisionEffects struct {
	status, action, actor, reason string
	decided                       bool
	reportStatus, currentDecision string
	receipts, audits, notices     int
}

func expectAppealDecisionEffects(t *testing.T, f caseTestFixture, report, appeal, actor, reason string, want appealDecisionEffects) {
	t.Helper()
	var got appealDecisionEffects
	err := f.db.QueryRow(f.ctx, `SELECT a.status, coalesce(a.action, ''), coalesce(a.actor_id::text, ''), coalesce(a.reason, ''),
		a.decided_at IS NOT NULL, r.status, coalesce(r.current_decision_id::text, ''),
		(SELECT count(*) FROM public.staff_directory_requests WHERE actor_id=$3 AND operation='decide_appeal' AND result_id=a.id),
		(SELECT count(*) FROM public.staff_audit_events
		 WHERE actor_id=$3 AND action='moderate' AND target_type='report' AND target_id=r.id AND reason=$4),
		(SELECT count(*) FROM public.moderation_notices WHERE report_id=r.id)
		FROM public.report_appeals a JOIN public.reports r ON r.id=a.report_id WHERE r.id=$1 AND a.id=$2`,
		report, appeal, actor, reason).
		Scan(&got.status, &got.action, &got.actor, &got.reason, &got.decided, &got.reportStatus, &got.currentDecision,
			&got.receipts, &got.audits, &got.notices)
	if err != nil || got != want {
		t.Fatalf("appeal decision effects: got %+v, want %+v, query error: %v", got, want, err)
	}
}

func testStaffAppealDecision(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	admin := staffAuthFixture{fixture: f.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN")}
	scope := responderTestFixture{caseTestFixture: f, admin: admin}
	email, staffID := admin.staffAccount(t)
	grant := scope.grantResponderReviewer(t, staffID)
	staff, factor, _ := admin.enrollStaff(t, email, staffID)
	admin.regionalStepUp(t, staff, factor)
	report := decode[moderationReceipt](t, f.api(http.MethodPost, "/reports", reportBody("case", chat.item.ID), chat.assignee.access, newID(t)), 201)
	path := "/reports/" + report.ID
	decideReport := func(action string) moderationReceipt {
		t.Helper()
		body := map[string]string{"action": action, "reason": "DEMO decide the report"}
		return decode[moderationReceipt](t, admin.staff(http.MethodPost, path+"/decision", body, staff, newID(t)), 200)
	}
	openAppeal := func() moderationReceipt {
		t.Helper()
		body := map[string]string{"explanation": "DEMO ask to reconsider the report"}
		return decode[moderationReceipt](t, f.api(http.MethodPost, path+"/appeal", body, chat.assignee.access, newID(t)), 201)
	}
	appealDecision := func(action, reason, key string) response {
		return admin.staff(http.MethodPost, path+"/appeal/decision", map[string]string{"action": action, "reason": reason}, staff, key)
	}
	const reopenReason, affirmReason = "DEMO reopen the report", "DEMO affirm the decision"
	firstDecision := decideReport("uphold")
	reopenKey := newID(t)
	reopen := func() response { return appealDecision("reopen_review", reopenReason, reopenKey) }
	wantError(t, reopen(), 409, "TRANSITION_NOT_ALLOWED")
	firstAppeal := openAppeal()
	t.Run("a late audit failure rolls back the reopen and receipt", func(t *testing.T) {
		f.caseDDL(t, `CREATE FUNCTION public.demo_fail_appeal_decision_audit() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF EXISTS (
					SELECT 1 FROM public.reports r JOIN public.report_appeals a ON a.report_id=r.id
					JOIN public.staff_directory_requests q ON q.result_id=a.id AND q.operation='decide_appeal'
					WHERE r.id=NEW.target_id AND r.status='pending_review' AND r.current_decision_id IS NULL
					AND a.status='resolved' AND a.action='reopen_review'
					AND a.actor_id=NEW.actor_id AND q.actor_id=NEW.actor_id
				) THEN
					RAISE EXCEPTION 'DEMO late appeal audit failure';
				END IF;
				RETURN NEW;
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_appeal_decision_audit()") })
		f.caseDDL(t, `CREATE TRIGGER demo_fail_appeal_decision_audit BEFORE INSERT ON public.staff_audit_events
			FOR EACH ROW WHEN (NEW.action='moderate' AND NEW.target_type='report')
			EXECUTE FUNCTION public.demo_fail_appeal_decision_audit()`)
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_appeal_decision_audit ON public.staff_audit_events") })
		wantError(t, reopen(), 503, "PROVIDER_UNAVAILABLE")
		expectAppealDecisionEffects(t, f, report.ID, firstAppeal.ID, staffID, reopenReason, appealDecisionEffects{
			status: "pending_review", reportStatus: "resolved", currentDecision: firstDecision.ID, notices: 1,
		})
	})
	left, right := race(reopen)
	reopened := moderationReceipt{ID: firstAppeal.ID, Status: "resolved"}
	for _, res := range []response{left, right} {
		if got := decode[moderationReceipt](t, res, 200); got != reopened {
			t.Fatal("reopening replay returned the wrong appeal receipt")
		}
	}
	reopenEffects := appealDecisionEffects{
		status: "resolved", action: "reopen_review", actor: staffID, reason: reopenReason, decided: true,
		reportStatus: "pending_review", receipts: 1, audits: 1, notices: 1,
	}
	expectAppealDecisionEffects(t, f, report.ID, firstAppeal.ID, staffID, reopenReason, reopenEffects)

	secondDecision := decideReport("uphold")
	secondAppeal := openAppeal()
	if secondAppeal.ID == firstAppeal.ID {
		t.Fatal("new final decision did not get its own appeal")
	}
	t.Run("reopening replay leaves the newer appeal pending", func(t *testing.T) {
		if got := decode[moderationReceipt](t, reopen(), 200); got != reopened {
			t.Fatal("replay did not return the original appeal outcome")
		}
		expectAppealDecisionEffects(t, f, report.ID, secondAppeal.ID, staffID, affirmReason, appealDecisionEffects{
			status: "pending_review", reportStatus: "resolved", currentDecision: secondDecision.ID, notices: 2,
		})
	})
	affirmKey := newID(t)
	affirm := func() response { return appealDecision("affirm", affirmReason, affirmKey) }
	for range 2 {
		if got := decode[moderationReceipt](t, affirm(), 200); got != (moderationReceipt{ID: secondAppeal.ID, Status: "dismissed"}) {
			t.Fatal("affirming replay returned the wrong appeal receipt")
		}
	}
	affirmEffects := appealDecisionEffects{
		status: "dismissed", action: "affirm", actor: staffID, reason: affirmReason, decided: true,
		reportStatus: "resolved", currentDecision: secondDecision.ID, receipts: 1, audits: 1, notices: 2,
	}
	expectAppealDecisionEffects(t, f, report.ID, secondAppeal.ID, staffID, affirmReason, affirmEffects)
	t.Run("appeal replay requires fresh step-up", func(t *testing.T) {
		admin.expireRegionalStepUp(t, staff)
		wantError(t, reopen(), 403, "STAFF_STEP_UP_REQUIRED")
		wantError(t, affirm(), 403, "STAFF_STEP_UP_REQUIRED")
		expectAppealDecisionEffects(t, f, report.ID, secondAppeal.ID, staffID, affirmReason, affirmEffects)
	})
	t.Run("appeal replay requires current staff scope", func(t *testing.T) {
		scope.regionID = admin.staffRegion(t)
		scope.grantResponderReviewer(t, staffID)
		f.exec(t, "UPDATE public.staff_grants SET revoked_at=clock_timestamp() WHERE id=$1", grant)
		wantError(t, reopen(), 404, "NOT_FOUND")
		wantError(t, affirm(), 404, "NOT_FOUND")
		expectAppealDecisionEffects(t, f, report.ID, secondAppeal.ID, staffID, affirmReason, affirmEffects)
		reopenEffects.reportStatus, reopenEffects.currentDecision, reopenEffects.notices = "resolved", secondDecision.ID, 2
		expectAppealDecisionEffects(t, f, report.ID, firstAppeal.ID, staffID, reopenReason, reopenEffects)
	})
}
