package integration

import (
	"bytes"
	"net/http"
	"os"
	"testing"
)

type moderationReceipt struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type reportDecisionEffects struct {
	status, decision                   string
	decisions, notices, receipts, logs int
}

func expectReportDecisionEffects(t *testing.T, f caseTestFixture, id, actor string, want reportDecisionEffects) {
	t.Helper()
	var got reportDecisionEffects
	err := f.db.QueryRow(f.ctx, `SELECT r.status, coalesce(r.current_decision_id::text, ''),
		(SELECT count(*) FROM public.report_decisions WHERE report_id=r.id),
		(SELECT count(*) FROM public.moderation_notices WHERE report_id=r.id AND message_key='reports.review_complete'),
		(SELECT count(*) FROM public.staff_directory_requests WHERE actor_id=$2 AND operation='decide_report'),
		(SELECT count(*) FROM public.staff_audit_events WHERE actor_id=$2 AND target_type='report' AND target_id=r.id AND action='moderate')
		FROM public.reports r WHERE r.id=$1`, id, actor).
		Scan(&got.status, &got.decision, &got.decisions, &got.notices, &got.receipts, &got.logs)
	if err != nil || got != want {
		t.Fatalf("report decision effects: got %+v, want %+v, query error: %v", got, want, err)
	}
}

func reportBody(kind, id string) map[string]string {
	return map[string]string{"target_type": kind, "target_id": id, "reason": "other", "explanation": "DEMO private complaint evidence"}
}

func TestReportModerationIntegration(t *testing.T) {
	if os.Getenv("ASOS_REPORT_MODERATION") != "1" {
		t.Skip("requires isolated PostGIS, Mailpit and staff API")
	}
	t.Run("targets are reauthorized after block, release and message removal", testReportTargetGrants)
	t.Run("scoped adjudication, rollback, notices and one appeal per final decision", testReportReview)
	t.Run("staff appeal decisions keep their report and receipt atomic", testStaffAppealDecision)
	t.Run("manual report replies keep the reporter and receipt scoped", testManualReportReply)
	t.Run("message access is exact and audited under current scope", testReportMessageAccess)
}

func testReportTargetGrants(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	msg := chat.send(t, caseMessageCommand{AssignmentID: chat.assignment, ClientID: newID(t), Text: "DEMO private message"}, chat.reporter, newID(t))
	submit := func(actor, kind, id, key string) response {
		return f.api(http.MethodPost, "/reports", reportBody(kind, id), actor, key)
	}
	_, stranger := f.reporter(t)
	wantError(t, submit(stranger, "message", msg.ID, newID(t)), 404, "NOT_FOUND")
	wantError(t, submit(stranger, "user", chat.reporter.id, newID(t)), 404, "NOT_FOUND")
	keys := map[string]string{"case": newID(t), "user": newID(t), "message": newID(t)}
	ids := map[string]string{"case": chat.item.ID, "user": chat.reporter.id, "message": msg.ID}
	for _, kind := range []string{"case", "user", "message"} {
		a, b := race(func() response { return submit(chat.assignee.access, kind, ids[kind], keys[kind]) })
		got, again := decode[moderationReceipt](t, a, 201), decode[moderationReceipt](t, b, 201)
		if got.ID == "" || got != again || got.Status != "pending_review" {
			t.Fatalf("inconsistent concurrent %s report", kind)
		}
		assertCaseFields(t, decode[caseObject](t, a, 201), "id", "status")
		assertCaseNoStore(t, b)
	}
	f.exec(t, "UPDATE public.case_messages SET moderation_state='hidden' WHERE id=$1", msg.ID)
	wantError(t, submit(chat.assignee.access, "message", msg.ID, keys["message"]), 404, "NOT_FOUND")
	f.exec(t, "UPDATE public.case_messages SET moderation_state='visible' WHERE id=$1", msg.ID)
	f.assignmentCommand(chat.path+"/release", map[string]string{"reason": "DEMO finish interaction"}, chat.assignee.access, newID(t), 2).want(t, 200)
	wantError(t, submit(chat.assignee.access, "user", chat.reporter.id, keys["user"]), 404, "NOT_FOUND")
	wantError(t, submit(chat.assignee.access, "message", msg.ID, keys["message"]), 404, "NOT_FOUND")
	submit(chat.reporter.access, "message", msg.ID, newID(t)).want(t, 201)
	f.block(chat.reporter, chat.assignee.id, newID(t)).want(t, 200)
	wantError(t, submit(chat.assignee.access, "case", chat.item.ID, keys["case"]), 404, "NOT_FOUND")
	wantError(t, submit(chat.reporter.access, "message", msg.ID, newID(t)), 404, "NOT_FOUND")
}

func testReportReview(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	admin := staffAuthFixture{fixture: f.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN")}
	scope := responderTestFixture{caseTestFixture: f, admin: admin}
	email, staffID := admin.staffAccount(t)
	grant := scope.grantResponderReviewer(t, staffID)
	staff, factor, _ := admin.enrollStaff(t, email, staffID)
	otherEmail, otherID := admin.staffAccount(t)
	scope.regionID = admin.staffRegion(t)
	scope.grantResponderReviewer(t, otherID)
	outside, _, _ := admin.enrollStaff(t, otherEmail, otherID)
	post := func(path string, body any, credentials staffCredentials, key string) response {
		return admin.staff(http.MethodPost, path, body, credentials, key)
	}
	get := func(path string, credentials staffCredentials) response {
		return admin.staff(http.MethodGet, path, nil, credentials, "")
	}
	report := reportBody("case", chat.item.ID)
	httpKey := newID(t)
	submit := func(body map[string]string, key string) response {
		return f.api(http.MethodPost, "/reports", body, chat.assignee.access, key)
	}
	r := decode[moderationReceipt](t, submit(report, httpKey), 201)
	changed := reportBody("case", chat.item.ID)
	changed["reason"] = "spam_or_fraud"
	wantError(t, submit(changed, httpKey), 409, "IDEMPOTENCY_KEY_REUSED")
	second := decode[moderationReceipt](t, submit(changed, newID(t)), 201)
	if r.ID == second.ID {
		t.Fatal("independent complaint was lost")
	}
	path := "/reports/" + r.ID
	wantError(t, get(path, outside), 404, "NOT_FOUND")
	detail := get(path, staff)
	assertCaseFields(t, decode[caseObject](t, detail, 200), "id", "region_id", "target_type", "target_id", "category", "status", "created_at", "reporter_id", "explanation", "appeal")
	if !bytes.Contains(detail.body, []byte(report["explanation"])) {
		t.Fatal("authorized complaint detail omitted its explanation")
	}
	query := "/reports?region_id=" + f.regionID + "&target_type=case&status=pending_review&limit=1"
	page := decode[casePage[caseObject]](t, get(query, staff), 200)
	if len(page.Items) != 1 || page.Next == nil {
		t.Fatal("scoped reports queue did not paginate")
	}
	assertCaseFields(t, page.Items[0], "id", "region_id", "target_type", "target_id", "category", "status", "created_at", "appeal_status")
	get(query+"&cursor="+*page.Next, staff).want(t, 200)
	wantError(t, get("/reports?cursor="+*page.Next, staff), 400, "VALIDATION_FAILED")
	foreignPage := decode[casePage[caseObject]](t, get("/reports", outside), 200)
	if len(foreignPage.Items) != 0 {
		t.Fatal("foreign queue contained a report")
	}
	decisionBody := map[string]string{"action": "uphold", "reason": "Review synthetic policy violation"}
	decisionKey := newID(t)
	decide := func() response { return post(path+"/decision", decisionBody, staff, decisionKey) }
	wantError(t, post(path+"/decision", decisionBody, staffCredentials{cookie: staff.cookie}, decisionKey), 403, "CSRF_INVALID")
	admin.expireRegionalStepUp(t, staff)
	wantError(t, decide(), 403, "STAFF_STEP_UP_REQUIRED")
	admin.regionalStepUp(t, staff, factor)
	t.Run("contention leaves the request retryable", func(t *testing.T) {
		tx, err := f.db.Begin(f.ctx)
		if err != nil {
			t.Fatal("could not prepare report lock")
		}
		defer tx.Rollback(f.ctx)
		if _, err := tx.Exec(f.ctx, "SELECT id FROM public.reports WHERE id=$1 FOR UPDATE", r.ID); err != nil {
			t.Fatal("could not lock synthetic report")
		}
		wantError(t, decide(), 409, "REQUEST_IN_PROGRESS")
	})
	t.Run("notice failure rolls back the review", func(t *testing.T) {
		f.caseDDL(t, "ALTER TABLE public.moderation_notices ADD CONSTRAINT demo_fail_report_notice CHECK(message_key <> 'reports.review_complete') NOT VALID")
		t.Cleanup(func() { f.caseDDL(t, "ALTER TABLE public.moderation_notices DROP CONSTRAINT demo_fail_report_notice") })
		wantError(t, decide(), 503, "PROVIDER_UNAVAILABLE")
		expectReportDecisionEffects(t, f, r.ID, staffID, reportDecisionEffects{status: "pending_review"})
	})
	t.Run("audit failure after notice and receipt rolls back the decision", func(t *testing.T) {
		f.caseDDL(t, `CREATE FUNCTION public.demo_fail_report_decision_audit() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF EXISTS (
					SELECT 1 FROM public.reports r JOIN public.staff_directory_requests q
					ON q.result_id=r.current_decision_id AND q.actor_id=NEW.actor_id AND q.operation='decide_report'
					JOIN public.moderation_notices n
					ON n.report_id=r.id AND n.recipient_id=r.reporter_id AND n.message_key='reports.review_complete'
					WHERE r.id=NEW.target_id AND r.status='resolved'
				) THEN
					RAISE EXCEPTION 'DEMO late decision audit failure';
				END IF;
				RETURN NEW;
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_report_decision_audit()") })
		f.caseDDL(t, `CREATE TRIGGER demo_fail_report_decision_audit BEFORE INSERT ON public.staff_audit_events
			FOR EACH ROW WHEN (NEW.action='moderate' AND NEW.target_type='report')
			EXECUTE FUNCTION public.demo_fail_report_decision_audit()`)
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_report_decision_audit ON public.staff_audit_events") })
		wantError(t, decide(), 503, "PROVIDER_UNAVAILABLE")
		expectReportDecisionEffects(t, f, r.ID, staffID, reportDecisionEffects{status: "pending_review"})
	})
	// Retry the same key and body after the late failure; both callers receive
	// the one decision for which the notice, receipt and audit committed.
	first, again := race(decide)
	d1, d2 := decode[moderationReceipt](t, first, 200), decode[moderationReceipt](t, again, 200)
	if d1 != d2 || d1.ID == "" || d1.Status != "resolved" {
		t.Fatal("decision replay did not preserve identity")
	}
	committed := reportDecisionEffects{status: "resolved", decision: d1.ID, decisions: 1, notices: 1, receipts: 1, logs: 1}
	expectReportDecisionEffects(t, f, r.ID, staffID, committed)
	t.Run("decision replay requires current case scope", func(t *testing.T) {
		tx, err := f.db.Begin(f.ctx)
		if err != nil {
			t.Fatal("could not begin synthetic case region change")
		}
		defer tx.Rollback(f.ctx)
		if _, err := tx.Exec(f.ctx, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, scope.regionID); err != nil {
			t.Fatal("could not prepare synthetic region change")
		}

		replied := make(chan response, 1)
		go func() { replied <- decide() }()
		// The joined report read can still see the old region. The later case
		// row lock must wait and recheck its scope after this update commits.
		f.waitForBlockProbe(t, tx.Conn().PgConn().PID(), replied)
		if err := tx.Commit(f.ctx); err != nil {
			t.Fatal("could not commit synthetic region change")
		}
		t.Cleanup(func() { f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID) })
		wantError(t, <-replied, 404, "NOT_FOUND")
		wantError(t, decide(), 404, "NOT_FOUND")
		expectReportDecisionEffects(t, f, r.ID, staffID, committed)
	})
	if current := decode[moderationReceipt](t, submit(report, httpKey), 201); current.ID != r.ID || current.Status != "resolved" {
		t.Fatal("mobile replay returned stale receipt")
	}
	wantError(t, post(path+"/decision", decisionBody, staff, newID(t)), 409, "TRANSITION_NOT_ALLOWED")
	replyKey := newID(t)
	reply := map[string]string{"reason": "Notify the reporter", "message_key": "reports.action_taken"}
	for range 2 {
		post(path+"/reply", reply, staff, replyKey).want(t, 202)
	}
	wantError(t, post(path+"/reply", map[string]string{"reason": "DEMO invalid template", "message_key": "reports.dismissed"}, staff, newID(t)), 409, "TRANSITION_NOT_ALLOWED")
	var automatic, manual int
	if err := f.db.QueryRow(f.ctx, `SELECT count(*) FILTER(WHERE message_key='reports.review_complete'),
        count(*) FILTER(WHERE message_key='reports.action_taken') FROM public.moderation_notices WHERE report_id=$1 AND recipient_id=$2`,
		r.ID, chat.assignee.id).Scan(&automatic, &manual); err != nil || automatic != 1 || manual != 1 {
		t.Fatal("final decision and manual reply did not enqueue exactly one owner notice each")
	}
	appealBody := map[string]string{"explanation": "DEMO private appeal evidence"}
	appealKey := newID(t)
	appeal := func(access, key string) response {
		return f.api(http.MethodPost, path+"/appeal", appealBody, access, key)
	}
	wantError(t, appeal(chat.reporter.access, appealKey), 404, "NOT_FOUND")
	first, again = race(func() response { return appeal(chat.assignee.access, appealKey) })
	a1, a2 := decode[moderationReceipt](t, first, 201), decode[moderationReceipt](t, again, 201)
	if a1 != a2 || a1.Status != "pending_review" || a1.ID == "" {
		t.Fatal("appeal replay did not preserve identity")
	}
	wantError(t, appeal(chat.assignee.access, newID(t)), 409, "TRANSITION_NOT_ALLOWED")
	pending := get("/reports?appeal_status=pending_review&region_id="+f.regionID, staff)
	if !bytes.Contains(pending.body, []byte(r.ID)) || bytes.Contains(pending.body, []byte(appealBody["explanation"])) {
		t.Fatal("appeal filter or summary privacy failed")
	}
	if !bytes.Contains(get(path, staff).body, []byte(appealBody["explanation"])) {
		t.Fatal("current appeal detail was omitted")
	}
	review := map[string]string{"action": "reopen_review", "reason": "Reconsider the synthetic complaint"}
	appealReviewKey := newID(t)
	for range 2 {
		post(path+"/appeal/decision", review, staff, appealReviewKey).want(t, 200)
	}
	if current := decode[moderationReceipt](t, appeal(chat.assignee.access, appealKey), 201); current.ID != a1.ID || current.Status != "resolved" {
		t.Fatal("appeal replay returned stale status")
	}
	if current := decode[moderationReceipt](t, submit(report, httpKey), 201); current.Status != "pending_review" {
		t.Fatal("review did not reopen the complaint")
	}
	post(path+"/decision", map[string]string{"action": "dismiss", "reason": decisionBody["reason"]}, staff, newID(t)).want(t, 200)
	if next := decode[moderationReceipt](t, appeal(chat.assignee.access, newID(t)), 201); next.ID == a1.ID {
		t.Fatal("a new final decision did not get a separate appeal")
	}
	review["action"] = "affirm"
	if resolved := decode[moderationReceipt](t, post(path+"/appeal/decision", review, staff, newID(t)), 200); resolved.Status != "dismissed" {
		t.Fatal("affirm did not dismiss the appeal")
	}
	var intact bool
	if err := f.db.QueryRow(f.ctx, `SELECT c.status='accepted' AND c.version=2 AND c.moderation_state='normal' AND
        EXISTS(SELECT 1 FROM public.case_assignments a WHERE a.id=$2 AND a.case_id=c.id AND a.ended_at IS NULL)
        FROM public.cases c WHERE c.id=$1`, chat.item.ID, chat.assignment).Scan(&intact); err != nil || !intact {
		t.Fatal("adjudication changed the SOS or active assignment")
	}
	scope.grantResponderReviewer(t, staffID)
	f.exec(t, "UPDATE public.staff_grants SET revoked_at=clock_timestamp() WHERE id=$1", grant)
	wantError(t, decide(), 404, "NOT_FOUND")
	wantError(t, post(path+"/reply", reply, staff, replyKey), 404, "NOT_FOUND")
	var denied int
	if err := f.db.QueryRow(f.ctx, "SELECT count(*) FROM public.staff_audit_events WHERE action='deny_access' AND target_type='report' AND target_id=$1", r.ID).Scan(&denied); err != nil || denied < 2 {
		t.Fatal("out-of-scope report access was not audited")
	}
}

func TestReportMediaTargetIntegration(t *testing.T) {
	if os.Getenv("ASOS_REPORT_MEDIA") != "1" {
		t.Skip("requires the disposable local media profile")
	}
	f := newPhotoFixture(t)
	id, owner := f.photoCase(t)
	photo := f.readyPhoto(t, id, owner)
	eligible := f.newAssignmentResponder(t, f.publication(t).Location)
	key := newID(t)
	submit := func() response {
		return f.api(http.MethodPost, "/reports", reportBody("media", photo), eligible.access, key)
	}
	wantError(t, submit(), 404, "NOT_FOUND")
	f.exec(t, "UPDATE public.case_media SET moderation_state='allowed_restricted',sensitivity='non_graphic' WHERE id=$1", photo)
	submit().want(t, 201)
	f.exec(t, "UPDATE public.case_media SET moderation_state='blocked' WHERE id=$1", photo)
	wantError(t, submit(), 404, "NOT_FOUND")
}
