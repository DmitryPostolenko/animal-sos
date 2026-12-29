package integration

import (
	"bytes"
	"net/http"
	"os"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
)

type outreachState struct {
	Task       string `json:"task_id"`
	Version    int
	Recipients []string
	Messages   []struct {
		Recipient, Type string
		Reply           *string
	}
}

func testPrivateOutreach(t *testing.T) {
	f := newCaseTestFixture(t, true)
	a := staffAuthFixture{fixture: f.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN")}
	email, actor := a.staffAccount(t)
	grant := (responderTestFixture{caseTestFixture: f, admin: a}).grantResponderReviewer(t, actor)
	staff, factor, _ := a.enrollStaff(t, email, actor)
	chat := f.assignedRecipientErasureChat(t)
	f.bindPushDevice(t, chat.recipient, "DEMO-outreach-"+newID(t))
	f.bindPushDevice(t, chat.reporterPush, "DEMO-outreach-"+newID(t))
	adminEmail, adminID := a.staffAccount(t)
	f.exec(t, "INSERT INTO public.staff_grants(account_id,role) VALUES ($1,'admin')", adminID)
	admin, mfa, _ := a.enrollStaff(t, adminEmail, adminID)
	a.regionalStepUp(t, admin, mfa)
	read := func() response { return a.staff(http.MethodGet, chat.path+"/outreach", nil, staff, "") }
	state := func() outreachState {
		t.Helper()
		res := read()
		assertCaseNoStore(t, res)
		return decode[outreachState](t, res, 200)
	}
	if s := state(); s.Task != "" || s.Version != 2 || len(s.Recipients) != 0 || len(s.Messages) != 0 {
		t.Fatal("unexpected channel before a stalled incident")
	}
	f.exec(t, "UPDATE public.cases SET updated_at=clock_timestamp()-interval '2 hours' WHERE id=$1", chat.item.ID)
	if _, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Process(f.ctx); err != nil {
		t.Fatal("failed to evaluate stalled case")
	}
	start := state()
	if start.Task == "" || len(start.Recipients) != 2 || len(start.Messages) != 0 {
		t.Fatal("missing reporter or assignee channel")
	}
	const reason = "DEMO private welfare check"
	post := func(credentials staffCredentials, action, role, key string, version int) response {
		return a.staffLifecycleCommand(chat.path+"/"+action, map[string]string{"task_id": start.Task, "reason": reason, "recipient": role}, credentials, key, version)
	}
	key := newID(t)
	remind := func() response { return post(staff, "remind", "reporter", key, 2) }
	bad := staff
	bad.csrf = ""
	wantError(t, post(bad, "remind", "reporter", key, 2), 403, "CSRF_INVALID")
	wantError(t, post(staff, "remind", "reporter", key, 1), 409, "VERSION_CONFLICT")
	wantError(t, post(staff, "remind", "other", key, 2), 400, "VALIDATION_FAILED")
	t.Run("late audit failure removes the inbox and receipt", func(t *testing.T) {
		f.failOutreachAudit(t)
		wantError(t, remind(), 503, "PROVIDER_UNAVAILABLE")
		assertCleanupDB(t, f, "rolled back reminder left side effects", `
       SELECT NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE outreach_task_id=$1)
       AND NOT EXISTS(SELECT 1 FROM public.staff_directory_requests WHERE actor_id=$2 AND operation='case_remind')`, start.Task, actor)
	})
	first, replay := race(remind)
	receipt := decode[caseObject](t, first, 201)
	prompt := caseString(receipt, "id")
	if prompt == "" || caseString(receipt, "state") != "posted" || caseString(decode[caseObject](t, replay, 201), "id") != prompt {
		t.Fatal("retry must return the original prompt")
	}
	assertCaseFields(t, receipt, "id", "state", "created_at")
	assertCaseNoStore(t, first)
	wantError(t, post(staff, "remind", "reporter", newID(t), 2), 409, "TRANSITION_NOT_ALLOWED")
	a.expireRegionalStepUp(t, staff)
	contactKey := newID(t)
	contact := func() response { return post(staff, "contact", "current_assignee", contactKey, 2) }
	wantError(t, contact(), 403, "STAFF_STEP_UP_REQUIRED")
	a.regionalStepUp(t, staff, factor)
	wantError(t, post(staff, "contact", "reporter", newID(t), 2), 409, "TRANSITION_NOT_ALLOWED")
	// Both scoped staff identities compete for the same remaining slot.
	otherKey := newID(t)
	otherPost := func() response { return post(admin, "contact", "current_assignee", otherKey, 2) }
	startRace, done := make(chan struct{}), make(chan response, 1)
	go func() { <-startRace; done <- otherPost() }()
	close(startRace)
	winner, loser := contact(), <-done
	if winner.status != 201 {
		winner, loser = loser, winner
		contact = otherPost
	}
	wantError(t, loser, 409, "TRANSITION_NOT_ALLOWED")
	contactID := caseString(decode[caseObject](t, winner, 201), "id")
	if caseString(decode[caseObject](t, contact(), 201), "id") != contactID {
		t.Fatal("winner replay duplicated the request")
	}
	if contactID == prompt || contactID == "" {
		t.Fatal("missing distinct second participant")
	}
	assertCleanupDB(t, f, "prompt created push or duplicate staff effects", `
    SELECT (SELECT count(*)=2 FROM public.in_app_notifications WHERE outreach_task_id=$1)
    AND NOT EXISTS(SELECT 1 FROM public.outbound_push_jobs j JOIN public.in_app_notifications n ON n.id=j.notification_id WHERE n.outreach_task_id=$1)
    AND (SELECT count(*)=2 FROM public.staff_audit_events WHERE target_id=$2 AND action IN ('send_reply','send_reminder') AND actor_id IN ($3,$4))`, start.Task, chat.item.ID, actor, adminID)
	if s := state(); len(s.Messages) != 2 || s.Messages[0].Reply != nil || s.Messages[1].Reply != nil {
		t.Fatal("posting is not a participant reply")
	}
	legacy := f.inbox(chat.reporter.access, "")
	legacy.want(t, 200)
	if bytes.Contains(legacy.body, []byte(prompt)) {
		t.Fatal("legacy client received an unknown notification")
	}
	checkPrompt := func(access, id, kind string, visible bool) {
		t.Helper()
		headers := http.Header{}
		headers.Set("Authorization", "Bearer "+access)
		headers.Set("X-Animal-SOS-Outreach", "true")
		got := f.request(http.MethodGet, apiURL+"/notifications", nil, headers)
		assertCaseNoStore(t, got)
		if bytes.Contains(got.body, []byte(reason)) {
			t.Fatal("internal reason exposed")
		}
		page := decode[inboxPage](t, got, 200)
		count := 0
		for _, item := range page.Items {
			if item.ID == id && item.Type == kind && item.CaseID != nil && *item.CaseID == chat.item.ID {
				count++
			}
		}
		if visible && count != 1 || !visible && count != 0 {
			t.Fatal("unexpected inbox visibility")
		}
	}
	checkPrompt(chat.reporter.access, prompt, "operator_reminder", true)
	checkPrompt(chat.assignee.access, contactID, "operator_contact", true)
	checkPrompt(chat.reporter.access, contactID, "operator_contact", false)
	answer := func(access, id, reply string) response {
		return f.api(http.MethodPost, "/notifications/"+id+"/reply", map[string]string{"reply": reply}, access, "")
	}
	wantError(t, answer(chat.reporter.access, contactID, "need_help"), 404, "NOT_FOUND")
	wantError(t, answer(chat.assignee.access, contactID, "arbitrary"), 400, "VALIDATION_FAILED")
	t.Run("a busy case does not consume the reply", func(t *testing.T) {
		held := f.holdBlockCase(t, chat.item.ID)
		defer held.Rollback(f.ctx)
		wantError(t, answer(chat.assignee.access, contactID, "still_active"), 409, "REQUEST_IN_PROGRESS")
		assertCleanupDB(t, f, "busy reply changed the prompt", "SELECT outreach_reply IS NULL AND read_at IS NULL FROM public.in_app_notifications WHERE id=$1", contactID)
	})
	left, right := race(func() response { return answer(chat.assignee.access, contactID, "need_help") })
	left.want(t, 204)
	right.want(t, 204)
	wantError(t, answer(chat.assignee.access, contactID, "still_active"), 409, "TRANSITION_NOT_ALLOWED")
	answer(chat.reporter.access, prompt, "still_active").want(t, 204)
	detail := f.api(http.MethodGet, "/notifications/"+contactID, nil, chat.assignee.access, "")
	if caseString(decode[caseObject](t, detail, 200), "outreach_reply") != "need_help" || bytes.Contains(detail.body, []byte(reason)) {
		t.Fatal("private answer unavailable or reason leaked")
	}
	replies := map[string]string{}
	for _, msg := range state().Messages {
		if msg.Reply != nil {
			replies[msg.Recipient] = *msg.Reply
		}
	}
	if replies["current_assignee"] != "need_help" || replies["reporter"] != "still_active" {
		t.Fatal("wrong participant replies")
	}
	t.Run("a regional transfer denies active reads and receipt replay", func(t *testing.T) {
		other := (stalledFixture{caseTestFixture: f}).otherRegion(t, true)
		f.exec(t, "UPDATE public.staff_grants SET region_id=$2 WHERE id=$1", grant, other)
		defer f.exec(t, "UPDATE public.staff_grants SET region_id=$2 WHERE id=$1", grant, f.regionID)
		wantError(t, read(), 404, "NOT_FOUND")
		wantError(t, remind(), 404, "NOT_FOUND")
	})
	remind().want(t, 201)
	// Isolate live eligibility from normal block-driven reassignment.
	f.exec(t, "INSERT INTO public.user_blocks(blocker_id,blocked_user_id) VALUES ($1,$2)", chat.reporter.id, chat.assignee.id)
	if s := state(); len(s.Recipients) != 1 || s.Recipients[0] != "reporter" || len(s.Messages) != 1 {
		t.Fatal("stale assignee channel or reply")
	}
	checkPrompt(chat.assignee.access, contactID, "operator_contact", false)
	wantError(t, contact(), 404, "NOT_FOUND")
	wantError(t, answer(chat.assignee.access, contactID, "need_help"), 404, "NOT_FOUND")
	wantError(t, f.api(http.MethodPost, "/notifications/"+contactID+"/read", nil, chat.assignee.access, ""), 404, "NOT_FOUND")
	f.exec(t, "DELETE FROM public.user_blocks WHERE blocker_id=$1 AND blocked_user_id=$2", chat.reporter.id, chat.assignee.id)
	a.staff(http.MethodPost, "/operator-tasks/"+start.Task+"/resolve", map[string]string{"reason": "DEMO welfare check reviewed"}, staff, newID(t)).want(t, 200)
	if s := state(); s.Task != "" || len(s.Messages) != 0 {
		t.Fatal("resolved incident still available")
	}
	wantError(t, remind(), 404, "NOT_FOUND")
	wantError(t, answer(chat.reporter.access, prompt, "still_active"), 404, "NOT_FOUND")
	wantError(t, f.api(http.MethodGet, "/notifications/"+prompt, nil, chat.reporter.access, ""), 404, "NOT_FOUND")
	f.exec(t, "UPDATE public.staff_grants SET revoked_at=statement_timestamp() WHERE id=$1", grant)
	wantError(t, read(), 403, "ACCESS_DENIED")
	wantError(t, remind(), 403, "ACCESS_DENIED")
	assertCleanupDB(t, f, "expected both answers before erasure",
		"SELECT count(outreach_reply)=2 FROM public.in_app_notifications WHERE outreach_task_id=$1", start.Task)
	a.staffLifecycleCommand(chat.path+"/deletion-request", map[string]any{"confirm": true, "reason": "DEMO requested case removal"}, admin, newID(t), 2).want(t, 204)
	assertCleanupDB(t, f, "case erasure must remove both prompts and replies",
		"SELECT NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE outreach_task_id=$1)", start.Task)
}

func (f caseTestFixture) failOutreachAudit(t *testing.T) {
	t.Helper()
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_outreach_audit() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
    IF EXISTS (SELECT 1 FROM public.in_app_notifications n
        JOIN public.staff_directory_requests d ON d.result_id=n.id
        WHERE d.operation='case_remind' AND d.actor_id=NEW.actor_id AND n.case_id=NEW.target_id
        AND n.type='operator_reminder') THEN
        RAISE EXCEPTION 'DEMO late outreach failure';
    END IF;
    RETURN NEW;
 END; $$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_outreach_audit()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_outreach BEFORE INSERT ON public.staff_audit_events
 FOR EACH ROW WHEN (NEW.action='send_reminder' AND NEW.reason='DEMO private welfare check')
 EXECUTE FUNCTION public.demo_fail_outreach_audit()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_outreach ON public.staff_audit_events") })
}
