package integration

import (
	"image/color"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
)

func TestModerationActionsIntegration(t *testing.T) {
	if os.Getenv("ASOS_MODERATION_ACTIONS") != "1" {
		t.Skip("requires the disposable API, staff API, PostGIS and Mailpit")
	}
	t.Run("restricted intake reaches the regional queue before matching", testRestrictedIntake)
	t.Run("restrict preserves coordination and hide transfers it to an operator", testCaseModeration)
	t.Run("restrict holds an ordinary assignment without granting private access", testRestrictedOrdinaryAssignment)
	t.Run("region and responder approval clear only restored assignment holds", testAssignmentAccessRecovery)
	t.Run("the reporter can withdraw the shared phone during an assignment hold", testHeldPhoneWithdrawal)
	t.Run("hidden message cannot escape through polling, replay or inbox", testMessageModeration)
	t.Run("message sanction fences a held delivery lease", testMessageModerationFencesLease)
	t.Run("the current report owner gets one safe in-app reply", testReportNoticeProjection)
	t.Run("warning and suspension protect the current recipient and transition together", testAccountModeration)
}

func (f caseTestFixture) moderationStaff(t *testing.T) (staffAuthFixture, staffCredentials) {
	t.Helper()
	admin := staffAuthFixture{fixture: f.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN")}
	scope := responderTestFixture{caseTestFixture: f, admin: admin}
	email, id := admin.staffAccount(t)
	scope.grantResponderReviewer(t, id)
	credentials, factor, _ := admin.enrollStaff(t, email, id)
	admin.regionalStepUp(t, credentials, factor)
	return admin, credentials
}

func testCaseModeration(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	staff, session := f.moderationStaff(t)
	// End the first staff page with the historical spelling, immediately
	// before the current writer records the restriction.
	f.exec(t, `INSERT INTO public.case_events (case_id, sequence, type, visibility_class, created_at)
		VALUES ($1, 3, 'moderation_changed', 'staff', statement_timestamp())`, chat.item.ID)
	assertMobileHistory := func(access, view string, types ...string) {
		t.Helper()
		reply := chat.api(http.MethodGet, chat.path+"/events", nil, access, "")
		assertCaseNoStore(t, reply)
		page := decode[casePage[caseObject]](t, reply, http.StatusOK)
		if page.View != view || len(page.Items) != len(types) || page.Next != nil {
			t.Fatal("mobile history did not keep staff moderation events private")
		}
		for i, kind := range types {
			assertEvent(t, page.Items[i], kind, view == "private")
		}
	}
	path := chat.path + "/moderation"
	restrict := map[string]string{"action": "restrict", "reason": "DEMO review a safety report"}
	key := newID(t)
	restricted := decode[staffVisibilityState](t, staff.staffLifecycleCommand(path, restrict, session, key, 2), http.StatusOK)
	if restricted.Status != "accepted" || restricted.Visibility != "restricted" || restricted.Moderation != "under_review" || restricted.Version != 3 {
		t.Fatal("restriction did not keep the current coordination")
	}
	staff.staffLifecycleCommand(path, restrict, session, key, 2).want(t, http.StatusOK)
	wantError(t, chat.api(http.MethodGet, chat.path, nil, "", ""), http.StatusNotFound, "NOT_FOUND")
	if f.operatorTaskCount(t, chat.item.ID, "assignment_hold") != 0 {
		t.Fatal("restriction put an eligible approved responder on hold")
	}
	f.assertReporterReview(t, chat.item.ID, chat.reporter.access, "assigned", "")
	if got := assertPrivateAssignmentResponse(t, chat.api(http.MethodGet, chat.path, nil, chat.assignee.access, ""),
		chat.item, chat.assignee.id, 3); got != chat.assignment {
		t.Fatal("restriction replaced the approved responder's assignment")
	}
	chat.list(chat.assignee, "").want(t, http.StatusOK)
	assertMobileHistory(chat.assignee.access, "private", "created", "assigned")
	hide := map[string]string{"action": "hide", "reason": "DEMO operator handoff"}
	wantError(t, staff.staffLifecycleCommand(path, hide, session, newID(t), 2), http.StatusConflict, "VERSION_CONFLICT")
	hideKey := newID(t)
	hideCase := func() response { return staff.staffLifecycleCommand(path, hide, session, hideKey, 3) }
	beforeHide := f.readCaseVisibilityEffects(t, chat.item.ID)
	if beforeHide.publicPosition != "" {
		t.Fatal("restriction left a public position in storage")
	}
	t.Run("late visibility audit failure restores the case assignment and receipt", func(t *testing.T) {
		f.failLateCaseVisibilityAudit(t)
		wantError(t, hideCase(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if got := f.readCaseVisibilityEffects(t, chat.item.ID); got != beforeHide {
			t.Fatalf("late visibility audit changed case effects: got %+v, before %+v", got, beforeHide)
		}
		chat.list(chat.assignee, "").want(t, http.StatusOK)
	})
	first, retry := race(hideCase)
	hidden := decode[staffVisibilityState](t, first, http.StatusOK)
	if hidden.Status != "open" || hidden.Visibility != "hidden" || hidden.Moderation != "blocked" || hidden.Version != 5 {
		t.Fatal("hiding did not release the assignee and retain the case")
	}
	if got := decode[staffVisibilityState](t, retry, http.StatusOK); got != hidden {
		t.Fatal("concurrent hide replay did not read the one hidden case")
	}
	afterHide := f.readCaseVisibilityEffects(t, chat.item.ID)
	if afterHide.assignment != "" || afterHide.endReason != "case_visibility_moderated" || afterHide.events != beforeHide.events+2 ||
		afterHide.jobs != beforeHide.jobs+2 || afterHide.handoffs != beforeHide.handoffs+1 ||
		afterHide.receipts != beforeHide.receipts+1 || afterHide.writes != beforeHide.writes+1 || afterHide.reads != beforeHide.reads+2 {
		t.Fatalf("unexpected visibility effects after hide replay: got %+v, before %+v", afterHide, beforeHide)
	}
	wantError(t, chat.list(chat.assignee, ""), http.StatusNotFound, "NOT_FOUND")
	if f.operatorTaskCount(t, chat.item.ID, "assignment_handoff") != 1 {
		t.Fatal("hiding did not create the operator handoff")
	}
	staff.staff(http.MethodGet, "/operator-tasks?kind=assignment_handoff&state=open", nil, session, "").want(t, http.StatusOK)
	restore := map[string]string{"action": "restore", "reason": "DEMO verified safe listing"}
	restored := decode[staffVisibilityState](t, staff.staffLifecycleCommand(path, restore, session, newID(t), 5), http.StatusOK)
	if restored.Status != "open" || restored.Visibility != "listed" || restored.Moderation != "normal" || restored.Version != 6 {
		t.Fatal("restoring did not reopen access at the expected version")
	}
	chat.api(http.MethodGet, chat.path, nil, "", "").want(t, http.StatusOK)
	var dispatches int
	err := f.db.QueryRow(f.ctx, `SELECT count(*) FROM public.current_dispatch_jobs j
		JOIN public.outbox_jobs o ON o.id=j.id JOIN public.case_events e ON e.id=o.event_id WHERE e.case_id=$1`, chat.item.ID).Scan(&dispatches)
	if err != nil || dispatches != 1 {
		t.Fatal("restored case did not start exactly one new dispatch")
	}
	t.Run("old visibility receipt rereads the current projection without another write", func(t *testing.T) {
		want := f.readCaseVisibilityEffects(t, chat.item.ID)
		if want.publicPosition == "" {
			t.Fatal("restoring the ordinary case did not regenerate its public position")
		}
		want.reads++
		if got := decode[staffVisibilityState](t, hideCase(), http.StatusOK); got != restored {
			t.Fatal("the old hide receipt did not return the current restored case")
		}
		if got := f.readCaseVisibilityEffects(t, chat.item.ID); got != want {
			t.Fatalf("old hide receipt wrote more than a private-read audit: got %+v, want %+v", got, want)
		}
	})
	assertMobileHistory(chat.reporter.access, "private", "created", "assigned", "assignment_released")
	assertMobileHistory("", "safe", "created", "assigned", "assignment_released")
	continuation := chat.assertStaffModerationHistory(t, staff, session)
	t.Run("visibility replay requires current scope and fresh MFA", func(t *testing.T) {
		foreignRegion := staff.staffRegion(t)
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, foreignRegion)
		t.Cleanup(func() { f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID) })
		wantError(t, staff.staff(http.MethodGet, continuation, nil, session, ""), http.StatusNotFound, "NOT_FOUND")
		wantError(t, hideCase(), http.StatusNotFound, "NOT_FOUND")
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID)
		staff.expireRegionalStepUp(t, session)
		wantError(t, hideCase(), http.StatusForbidden, "STAFF_STEP_UP_REQUIRED")
	})
}

func (chat caseMessageFixture) assertStaffModerationHistory(t *testing.T, staff staffAuthFixture, session staffCredentials) string {
	t.Helper()
	path := chat.path + "/events?limit=3"
	want := [][]string{
		{"created", "assigned", "moderation_changed"},
		{"moderation_changed", "assignment_released", "moderation_changed"},
		{"moderation_changed"},
	}
	var ids []string
	next := path
	for i, types := range want {
		reply := staff.staff(http.MethodGet, next, nil, session, "")
		assertCaseNoStore(t, reply)
		page := decode[casePage[caseObject]](t, reply, http.StatusOK)
		if page.View != "private" || len(page.Items) != len(types) || (page.Next != nil) != (i < len(want)-1) {
			t.Fatalf("unexpected staff moderation history page %d", i+1)
		}
		for j, kind := range types {
			assertEvent(t, page.Items[j], kind, true)
			ids = append(ids, caseString(page.Items[j], "id"))
		}
		if page.Next != nil {
			next = path + "&cursor=" + url.QueryEscape(*page.Next)
		}
	}

	var storedIDs, staffTypes []string
	var audits int
	err := chat.db.QueryRow(chat.ctx, `SELECT array_agg(id::text ORDER BY sequence),
		array_agg(type ORDER BY sequence) FILTER (WHERE visibility_class='staff'),
		(SELECT count(*) FROM public.staff_audit_events WHERE target_type='case' AND target_id=$1 AND action='moderate')
		FROM public.case_events WHERE case_id=$1`, chat.item.ID).Scan(&storedIDs, &staffTypes, &audits)
	if err != nil || !slices.Equal(ids, storedIDs) || audits != 3 ||
		!slices.Equal(staffTypes, []string{"moderation_changed", "case_moderated", "case_moderated", "case_moderated"}) {
		t.Fatal("staff history must preserve every event in sequence, its stored spelling and the three moderation audits")
	}
	return next
}

type staffMessageDecision struct {
	ID        string    `json:"id"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updated_at"`
}

func testMessageModeration(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	staff, session := f.moderationStaff(t)
	command := caseMessageCommand{chat.assignment, newID(t), "DEMO chat to be hidden"}
	key := newID(t)
	message := chat.send(t, command, chat.reporter, key)
	visible := assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)
	job := f.messageSanctionJob(t, message.ID)
	f.deliverNotice(t, job)
	f.assertNoticeJob(t, job, "done", 1, 1)
	inboxID := f.noticeID(t, job, chat.assignee.id)
	inbox := func() response {
		return f.api(http.MethodGet, "/notifications/"+inboxID, nil, chat.assignee.access, "")
	}
	inbox().want(t, http.StatusOK)
	path := "/messages/" + message.ID + "/moderation"
	hide := map[string]string{"action": "hide", "reason": "DEMO moderation"}
	hideKey := newID(t)
	hideMessage := func() response { return staff.staff(http.MethodPost, path, hide, session, hideKey) }
	before := f.readMessageSanctionEffects(t, message.ID)
	if before.state != "visible" || before.moderatedAt != "" || before.revision != 0 ||
		before.jobStatus != "done" || before.notices != 1 || before.receipts != 0 || before.audits != 0 {
		t.Fatalf("expected one committed notice and an unmoderated message, received %+v", before)
	}
	pollUsingOldCursor := func() response { return chat.list(chat.assignee, "?after_cursor="+url.QueryEscape(visible.After)) }
	t.Run("late message audit failure restores the delivered inbox and old cursor", func(t *testing.T) {
		f.failLateMessageSanctionAudit(t)
		wantError(t, hideMessage(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if got := f.readMessageSanctionEffects(t, message.ID); got != before {
			t.Fatalf("late audit changed message, revision, job, inbox or receipt: got %+v, before %+v", got, before)
		}
		inbox().want(t, http.StatusOK)
		assertMessagePage(t, pollUsingOldCursor())
		assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)
	})

	first, retry := race(hideMessage)
	hidden := decode[staffMessageDecision](t, first, http.StatusOK)
	if hidden.ID != message.ID || hidden.State != "hidden" || hidden.UpdatedAt.IsZero() ||
		decode[staffMessageDecision](t, retry, http.StatusOK) != hidden {
		t.Fatal("same-key retry did not return the one committed hidden state")
	}
	after := f.readMessageSanctionEffects(t, message.ID)
	want := before
	want.state, want.revision, want.notices, want.receipts, want.audits = "hidden", 1, 0, 1, 1
	want.moderatedAt = after.moderatedAt
	if after.moderatedAt == "" || after != want {
		t.Fatalf("hide should change the message once, delete its inbox and leave the done job alone: got %+v, want %+v", after, want)
	}
	wantError(t, pollUsingOldCursor(), http.StatusBadRequest, "VALIDATION_FAILED")
	hiddenPage := assertMessagePage(t, chat.list(chat.assignee, ""))
	wantError(t, chat.post(command, chat.reporter, key), http.StatusNotFound, "NOT_FOUND")
	wantError(t, inbox(), http.StatusNotFound, "NOT_FOUND")
	restore := map[string]string{"action": "restore", "reason": "DEMO review complete"}
	restored := decode[staffMessageDecision](t, staff.staff(http.MethodPost, path, restore, session, newID(t)), http.StatusOK)
	if restored.ID != message.ID || restored.State != "visible" || restored.UpdatedAt.Before(hidden.UpdatedAt) {
		t.Fatal("restoring the message did not return its current visible state")
	}
	wantError(t, chat.list(chat.assignee, "?after_cursor="+url.QueryEscape(hiddenPage.After)), http.StatusBadRequest, "VALIDATION_FAILED")
	assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)
	chat.post(command, chat.reporter, key).want(t, http.StatusCreated)
	t.Run("old hide receipt returns the current restored message", func(t *testing.T) {
		before := f.readMessageSanctionEffects(t, message.ID)
		if before.state != "visible" || before.revision != 2 || before.jobStatus != "done" || before.notices != 0 ||
			before.receipts != 2 || before.audits != 2 {
			t.Fatalf("restoring unexpectedly changed delivery or receipts: %+v", before)
		}
		if got := decode[staffMessageDecision](t, hideMessage(), http.StatusOK); got != restored {
			t.Fatal("old hide replay did not return the current visible message")
		}
		if got := f.readMessageSanctionEffects(t, message.ID); got != before {
			t.Fatal("old hide replay performed new writes")
		}
	})
	staff.staff(http.MethodPost, path, map[string]string{"action": "remove", "reason": "DEMO confirmed violation"}, session, newID(t)).want(t, http.StatusOK)
	wantError(t, staff.staff(http.MethodPost, path, map[string]string{"action": "restore", "reason": "DEMO denied"}, session, newID(t)),
		http.StatusConflict, "TRANSITION_NOT_ALLOWED")
	assertMessagePage(t, chat.list(chat.assignee, ""))
	t.Run("message sanction replay requires current scope and fresh MFA", func(t *testing.T) {
		foreign := staff.staffRegion(t)
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, foreign)
		t.Cleanup(func() { f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID) })
		wantError(t, hideMessage(), http.StatusNotFound, "NOT_FOUND")
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID)
		staff.expireRegionalStepUp(t, session)
		wantError(t, hideMessage(), http.StatusForbidden, "STAFF_STEP_UP_REQUIRED")
	})
}

func testMessageModerationFencesLease(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	staff, session := f.moderationStaff(t)
	message := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO leased message"}, chat.reporter, newID(t))
	job := f.messageSanctionJob(t, message.ID)
	other := chat.queueMessageNotice(t, chat.assignee)
	held := f.claimNotice(t, job)
	f.assertNoticeJob(t, job, "leased", 1, 0)

	path := "/messages/" + message.ID + "/moderation"
	hide := map[string]string{"action": "hide", "reason": "DEMO hide while delivery holds the lease"}
	key := newID(t)
	hideMessage := func() response { return staff.staff(http.MethodPost, path, hide, session, key) }
	t.Run("late message audit failure also restores the same lease", func(t *testing.T) {
		before := f.readMessageSanctionEffects(t, message.ID)
		if before.leaseToken != held.LeaseToken.String() || !before.leaseUntil {
			t.Fatal("the real worker lease was not current before the rollback test")
		}
		f.failLateMessageSanctionAudit(t)
		wantError(t, hideMessage(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if got := f.readMessageSanctionEffects(t, message.ID); got != before {
			t.Fatalf("late audit did not restore the original lease, message and receipt: got %+v, before %+v", got, before)
		}
	})
	hideMessage().want(t, http.StatusOK)
	f.assertNoticeJob(t, job, "superseded", 1, 0)
	retired := f.readMessageSanctionEffects(t, message.ID)
	if retired.leaseToken != "" || retired.leaseUntil || retired.jobError != "GRANT_OR_EVENT_STALE" {
		t.Fatalf("hide did not fully retire the held message lease: %+v", retired)
	}
	f.processNotice(t, held)
	f.assertNoticeJob(t, job, "superseded", 1, 0)
	restore := map[string]string{"action": "restore", "reason": "DEMO check original lease after restore"}
	staff.staff(http.MethodPost, path, restore, session, newID(t)).want(t, http.StatusOK)
	f.processNotice(t, held)
	f.assertNoticeJob(t, job, "superseded", 1, 0)
	f.assertNoticeJob(t, other, "pending", 0, 0)
}

func (f caseTestFixture) messageSanctionJob(t *testing.T, message string) string {
	t.Helper()
	var job string
	err := f.db.QueryRow(f.ctx, `SELECT j.id FROM public.outbox_jobs j
		JOIN public.case_messages m ON m.event_id=j.event_id WHERE m.id=$1 AND j.kind='case_message'`, message).Scan(&job)
	if err != nil {
		t.Fatal("message delivery job is missing")
	}
	return job
}

type messageSanctionEffects struct {
	state, moderatedAt, jobStatus, jobError, leaseToken string
	leaseUntil                                          bool
	revision                                            int64
	notices, receipts, audits                           int
}

func (f caseTestFixture) readMessageSanctionEffects(t *testing.T, message string) messageSanctionEffects {
	t.Helper()
	var out messageSanctionEffects
	err := f.db.QueryRow(f.ctx, `SELECT m.moderation_state,coalesce(m.moderated_at::text,''),c.chat_moderation_revision,
		j.status,coalesce(j.last_error_code,''),coalesce(j.lease_token::text,''),j.lease_until IS NOT NULL,
		(SELECT count(*) FROM public.in_app_notifications WHERE event_id=m.event_id AND type='case_message_received'),
		(SELECT count(*) FROM public.staff_directory_requests WHERE result_id=m.id AND operation='moderate_message'),
		(SELECT count(*) FROM public.staff_audit_events WHERE target_id=m.id AND target_type='message' AND action='moderate')
		FROM public.case_messages m JOIN public.cases c ON c.id=m.case_id
		JOIN public.outbox_jobs j ON j.event_id=m.event_id AND j.kind='case_message'
		WHERE m.id=$1`, message).Scan(&out.state, &out.moderatedAt, &out.revision, &out.jobStatus, &out.jobError,
		&out.leaseToken, &out.leaseUntil, &out.notices, &out.receipts, &out.audits)
	if err != nil {
		t.Fatalf("could not inspect synthetic message sanction effects: %v", err)
	}
	return out
}

func (f caseTestFixture) failLateMessageSanctionAudit(t *testing.T) {
	t.Helper()
	// Require the hide, history revision and receipt as well as each fixture's
	// original delivery effect being removed or fenced.
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_message_sanction_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.case_messages m JOIN public.cases c ON c.id=m.case_id
				JOIN public.outbox_jobs j ON j.event_id=m.event_id AND j.kind='case_message'
				JOIN public.staff_directory_requests q ON q.result_id=m.id AND q.actor_id=NEW.actor_id
				WHERE m.id=NEW.target_id AND m.moderation_state='hidden' AND m.moderated_at IS NOT NULL
				  AND c.chat_moderation_revision=1 AND q.operation='moderate_message'
				  AND ((NEW.reason='DEMO moderation' AND j.status='done') OR
				       (NEW.reason='DEMO hide while delivery holds the lease' AND j.status='superseded'
				        AND j.lease_token IS NULL AND j.lease_until IS NULL AND j.last_error_code='GRANT_OR_EVENT_STALE'))
				  AND NOT EXISTS (SELECT 1 FROM public.in_app_notifications
				                  WHERE event_id=m.event_id AND type='case_message_received')
			) THEN
				RAISE EXCEPTION 'DEMO late message sanction audit failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_message_sanction_audit()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_message_sanction_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN (NEW.action='moderate' AND NEW.target_type='message'
		                   AND NEW.reason IN ('DEMO moderation','DEMO hide while delivery holds the lease'))
		EXECUTE FUNCTION public.demo_fail_message_sanction_audit()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_message_sanction_audit ON public.staff_audit_events") })
}

func testAccountModeration(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	staff, session := f.moderationStaff(t)
	path := "/users/" + chat.reporter.id
	summary := decode[caseObject](t, staff.staff(http.MethodGet, path, nil, session, ""), http.StatusOK)
	assertCaseFields(t, summary, "id", "status", "display_name", "locale", "created_at")
	staff.staff(http.MethodGet, path+"/blocks", nil, session, "").want(t, http.StatusOK)
	contact := decode[caseObject](t, staff.staff(http.MethodPost, path+"/contact",
		map[string]string{"reason": "DEMO coordination contact"}, session, ""), http.StatusOK)
	assertCaseFields(t, contact, "type", "value")

	warning := map[string]string{"message_key": "moderation.safety_warning", "reason": "DEMO safety guidance"}
	key := newID(t)
	first := decode[caseObject](t, staff.staff(http.MethodPost, path+"/warn", warning, session, key), http.StatusAccepted)
	again := decode[caseObject](t, staff.staff(http.MethodPost, path+"/warn", warning, session, key), http.StatusAccepted)
	if string(first["id"]) != string(again["id"]) {
		t.Fatal("warning replay produced different outbox entries")
	}
	if _, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Moderation(f.ctx); err != nil {
		t.Fatalf("warning projection failed: %v", err)
	}
	if count, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Moderation(f.ctx); err != nil || count != 0 {
		t.Fatalf("warning projection replay wrote %d jobs, err=%v", count, err)
	}
	var noticeID string
	if err := f.db.QueryRow(f.ctx, `SELECT n.id FROM public.in_app_notifications n JOIN public.moderation_notices m ON m.id=n.event_id
		WHERE m.recipient_id=$1 AND m.report_id IS NULL`, chat.reporter.id).Scan(&noticeID); err != nil {
		t.Fatal("warning recipient did not get an in-app notification")
	}
	item := decode[caseObject](t, f.api(http.MethodGet, "/notifications/"+noticeID, nil, chat.reporter.access, ""), http.StatusOK)
	if string(item["type"]) != `"account_warning"` || string(item["account_warning_key"]) != `"moderation.safety_warning"` ||
		string(item["case_id"]) != "null" || string(item["report_id"]) != "null" || string(item["report_reply_key"]) != "null" {
		t.Fatal("warning escaped its safe projection")
	}
	wantError(t, f.api(http.MethodGet, "/notifications/"+noticeID, nil, chat.assignee.access, ""), http.StatusNotFound, "NOT_FOUND")

	message := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO chat before suspension"}, chat.reporter, newID(t))
	assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)
	suspend := map[string]string{"status": "suspended", "reason": "DEMO scoped suspension"}
	suspendKey := newID(t)
	suspendAccount := func() response { return staff.staff(http.MethodPost, path+"/status", suspend, session, suspendKey) }
	before := chat.readAccountSuspensionEffects(t)
	if before.accountStatus != "active" || before.familyID == "" || before.revokedAt != "" || before.region != "" ||
		before.caseStatus != "accepted" || before.version != 2 || before.assignmentEndedAt != "" ||
		before.releases != 0 || before.releaseJobs != 0 || before.handoffs != 0 || before.journal != 0 ||
		before.receipts != 0 || before.audits != 0 {
		t.Fatalf("unexpected starting account or assignment state: %+v", before)
	}
	t.Run("late account audit failure restores the original token chat and assignment", func(t *testing.T) {
		f.failLateAccountSuspensionAudit(t)
		wantError(t, suspendAccount(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if got := chat.readAccountSuspensionEffects(t); got != before {
			t.Fatalf("late account audit changed identity or coordination effects: got %+v, before %+v", got, before)
		}
		f.api(http.MethodGet, "/me", nil, chat.reporter.access, "").want(t, http.StatusOK)
		assertMessagePage(t, chat.list(chat.reporter, ""), message.ID)
		assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)
	})

	one, replay := race(suspendAccount)
	for _, reply := range []response{one, replay} {
		account := decode[caseObject](t, reply, http.StatusOK)
		if caseString(account, "id") != chat.reporter.id || caseString(account, "status") != "suspended" {
			t.Fatal("same-key retry did not return the committed suspended account")
		}
	}
	after := chat.readAccountSuspensionEffects(t)
	want := before
	want.accountStatus, want.region, want.caseStatus, want.version = "suspended", f.regionID, "open", 3
	want.revokedAt, want.assignmentEndedAt, want.releaseReason = after.revokedAt, after.assignmentEndedAt, "participant_suspended"
	want.releases, want.releaseJobs, want.handoffs, want.journal, want.receipts, want.audits = 1, 2, 1, 1, 1, 1
	if after.revokedAt == "" || after.assignmentEndedAt == "" || after != want {
		t.Fatalf("suspension should revoke and release once: got %+v, want %+v", after, want)
	}
	f.api(http.MethodGet, "/me", nil, chat.reporter.access, "").want(t, http.StatusUnauthorized)
	wantError(t, chat.list(chat.assignee, ""), http.StatusNotFound, "NOT_FOUND")
	var status string
	var matches int
	err := f.db.QueryRow(f.ctx, `SELECT status,(SELECT count(*) FROM public.responder_case_matches WHERE case_id=$1)
		FROM public.cases WHERE id=$1`, chat.item.ID).Scan(&status, &matches)
	if err != nil || status != "open" || matches != 0 || f.operatorTaskCount(t, chat.item.ID, "assignment_handoff") != 1 {
		t.Fatal("suspension did not preserve the case and safely transfer coordination")
	}
	staff.staff(http.MethodPost, path+"/status", map[string]string{"status": "active", "reason": "DEMO review complete"},
		session, newID(t)).want(t, http.StatusOK)
	f.api(http.MethodGet, "/me", nil, chat.reporter.access, "").want(t, http.StatusUnauthorized)
	t.Run("old suspension receipt returns the current restored account", func(t *testing.T) {
		want := after
		want.accountStatus, want.region = "active", ""
		want.receipts++
		want.audits++
		if got := decode[caseObject](t, suspendAccount(), http.StatusOK); caseString(got, "status") != "active" {
			t.Fatal("old suspension receipt did not return the current restored account")
		}
		if got := chat.readAccountSuspensionEffects(t); got != want {
			t.Fatalf("restoring or replaying unexpectedly changed the revoked family or coordination: got %+v, want %+v", got, want)
		}
	})

	responderPath := "/users/" + chat.assignee.id + "/status"
	chat.assignmentCommand(chat.path+"/claim", nil, chat.assignee.access, newID(t), 3).want(t, http.StatusOK)
	staff.staff(http.MethodPost, responderPath, suspend, session, newID(t)).want(t, http.StatusOK)
	var suspensionRegion string
	err = f.db.QueryRow(f.ctx, "SELECT suspension_region_id FROM public.identity_accounts WHERE id=$1 AND status='suspended'",
		chat.assignee.id).Scan(&suspensionRegion)
	if err != nil || suspensionRegion != f.regionID {
		t.Fatal("assignee suspension did not retain the region needed for scoped restoration")
	}
	staff.staff(http.MethodPost, responderPath, map[string]string{"status": "active", "reason": "DEMO regional restoration"},
		session, newID(t)).want(t, http.StatusOK)
	f.api(http.MethodGet, "/me", nil, chat.assignee.access, "").want(t, http.StatusUnauthorized)
	t.Run("account status replay requires current scope and fresh MFA", func(t *testing.T) {
		foreign := staff.staffRegion(t)
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, foreign)
		t.Cleanup(func() { f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID) })
		wantError(t, suspendAccount(), http.StatusNotFound, "NOT_FOUND")
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID)
		staff.expireRegionalStepUp(t, session)
		wantError(t, suspendAccount(), http.StatusForbidden, "STAFF_STEP_UP_REQUIRED")
	})
}

func testReportNoticeProjection(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	staff, session := f.moderationStaff(t)
	report := decode[moderationReceipt](t, f.api(http.MethodPost, "/reports",
		reportBody("case", chat.item.ID), chat.assignee.access, newID(t)), http.StatusCreated)
	path := "/reports/" + report.ID + "/decision"
	key := newID(t)
	command := map[string]string{"action": "dismiss", "reason": "DEMO report reviewed"}
	staff.staff(http.MethodPost, path, command, session, key).want(t, http.StatusOK)
	staff.staff(http.MethodPost, path, command, session, key).want(t, http.StatusOK)
	if _, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Moderation(f.ctx); err != nil {
		t.Fatalf("report notice processing failed: %v", err)
	}
	var id string
	var created, push int
	err := f.db.QueryRow(f.ctx, `SELECT min(n.id::text),count(*),(SELECT count(*) FROM public.outbound_push_jobs p
		JOIN public.in_app_notifications nt ON nt.id=p.notification_id WHERE nt.report_id=$1)
		FROM public.in_app_notifications n WHERE n.report_id=$1 AND n.recipient_id=$2`, report.ID, chat.assignee.id).
		Scan(&id, &created, &push)
	if err != nil || created != 1 || push != 0 {
		t.Fatal("report decision did not create precisely one safe in-app message")
	}
	notice := "/notifications/" + id
	safe := decode[caseObject](t, f.api(http.MethodGet, notice, nil, chat.assignee.access, ""), http.StatusOK)
	assertCaseFields(t, safe, "id", "type", "case_id", "report_id", "created_at", "read_at", "report_reply_key")
	if string(safe["type"]) != `"report_reply"` || string(safe["case_id"]) != "null" ||
		string(safe["report_id"]) != `"`+report.ID+`"` || string(safe["report_reply_key"]) != `"reports.review_complete"` {
		t.Fatal("the inbox reply included an incorrect or unsafe projection")
	}
	wantError(t, f.api(http.MethodGet, notice, nil, chat.reporter.access, ""), http.StatusNotFound, "NOT_FOUND")
	f.api(http.MethodPost, notice+"/read", nil, chat.assignee.access, "").want(t, http.StatusNoContent)
}

func TestModerationMediaIntegration(t *testing.T) {
	if os.Getenv("ASOS_MODERATION_MEDIA") != "1" {
		t.Skip("requires the disposable media stack")
	}
	t.Run("a private photo leaves the restricted intake in one regional queue", testRestrictedIntakeWithPhoto)
	t.Run("block prevents eligible previews and reapproval", testModerationBlocksEligiblePreview)
	t.Run("block revokes active responder and staff streams", testModerationBlocksActivePhotoStream)
	t.Run("block returns the trigger-fenced processing state", testModerationBlocksInFlightPhoto)
}

func testModerationBlocksEligiblePreview(t *testing.T) {
	f := newPhotoFixture(t)
	caseID, owner := f.photoCase(t)
	imageID := f.readyPhoto(t, caseID, owner)
	staff, session := f.caseTestFixture.moderationStaff(t)
	eligible := f.newAssignmentResponder(t, f.publication(t).Location)
	photoPath := "/media/" + imageID
	staff.staff(http.MethodGet, "/media?moderation_state=pending", nil, session, "").want(t, http.StatusOK)
	approve := map[string]string{"moderation_state": "allowed_restricted", "sensitivity": "non_graphic", "reason": "DEMO reviewed derivative"}
	staff.staff(http.MethodPost, photoPath+"/decision", approve, session, newID(t)).want(t, http.StatusOK)
	f.openPhoto(imageID, eligible.access, "preview", false).want(t, http.StatusOK)
	block := map[string]string{"moderation_state": "blocked", "sensitivity": "prohibited", "reason": "DEMO unsafe derivative"}
	key := newID(t)
	staff.staff(http.MethodPost, photoPath+"/decision", block, session, key).want(t, http.StatusOK)
	staff.staff(http.MethodPost, photoPath+"/decision", block, session, key).want(t, http.StatusOK)
	wantError(t, f.openPhoto(imageID, eligible.access, "preview", true), http.StatusNotFound, "NOT_FOUND")
	wantError(t, staff.staff(http.MethodPost, photoPath+"/decision", approve, session, newID(t)),
		http.StatusConflict, "TRANSITION_NOT_ALLOWED")
}

func testModerationBlocksActivePhotoStream(t *testing.T) {
	f := newPhotoFixture(t)
	caseID, owner := f.photoCase(t)
	id := f.readyPhoto(t, caseID, owner)
	staff, session := f.caseTestFixture.moderationStaff(t)
	responder := f.newAssignmentResponder(t, f.publication(t).Location)
	f.assignmentCommand("/cases/"+caseID+"/claim", nil, responder.access, newID(t), 1).want(t, http.StatusOK)
	path := "/media/" + id
	wantError(t, f.openPhoto(id, responder.access, "processed", true), http.StatusNotFound, "NOT_FOUND")
	allow := map[string]string{"moderation_state": "allowed_restricted", "sensitivity": "extreme", "reason": "DEMO reviewed photo"}
	allowKey := newID(t)
	allowPhoto := func() response { return staff.staff(http.MethodPost, path+"/decision", allow, session, allowKey) }
	allowed := decode[mediaState](t, allowPhoto(), http.StatusOK)
	grant := decode[mobilePhotoAccess](t, f.openPhoto(id, responder.access, "processed", true), http.StatusOK)
	if grant.Kind != "authorized_stream" || grant.Path != "/api/v1"+path+"/stream" {
		t.Fatal("restricted media did not use the authorized stream")
	}
	mobileStream := func() response { return f.api(http.MethodGet, path+"/stream", nil, responder.access, "") }
	assertPhotoBytes(t, mobileStream())
	staffGrant := decode[staffPhotoAccess](t, staff.staff(http.MethodPost, path+"/access",
		map[string]string{"rendition": "processed", "reason": "DEMO staff stream before the block"}, session, ""), http.StatusOK)
	if staffGrant.ID != id || staffGrant.Token == "" {
		t.Fatal("staff did not obtain a grant for the same photo")
	}

	block := map[string]string{"moderation_state": "blocked", "sensitivity": "prohibited", "reason": "DEMO block reviewed photo"}
	blockKey := newID(t)
	blockPhoto := func() response { return staff.staff(http.MethodPost, path+"/decision", block, session, blockKey) }
	before := f.readMediaDecisionEffects(t, id)
	wantAllowed := mediaState{ID: id, Processing: "ready", Moderation: "allowed_restricted", Sensitivity: "extreme"}
	if allowed != wantAllowed || before != (mediaDecisionEffects{state: wantAllowed, mobile: 1, staff: 1, receipts: 1, audits: 1}) {
		t.Fatalf("unexpected state before block: %+v", before)
	}
	t.Run("late media audit failure restores both existing grants", func(t *testing.T) {
		f.failLateMediaDecisionAudit(t)
		wantError(t, blockPhoto(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if got := f.readMediaDecisionEffects(t, id); got != before {
			t.Fatalf("late audit did not restore media, grants and receipt: got %+v, before %+v", got, before)
		}
		assertPhotoBytes(t, mobileStream())
	})

	wantBlocked := mediaState{ID: id, Processing: "ready", Moderation: "blocked", Sensitivity: "prohibited"}
	first, retry := race(blockPhoto)
	for _, reply := range []response{first, retry} {
		if got := decode[mediaState](t, reply, http.StatusOK); got != wantBlocked {
			t.Fatalf("block/replay returned %+v, want %+v", got, wantBlocked)
		}
	}
	after := mediaDecisionEffects{state: wantBlocked, receipts: before.receipts + 1, audits: before.audits + 1}
	if got := f.readMediaDecisionEffects(t, id); got != after {
		t.Fatalf("block/replay should revoke both grants and record the decision once: got %+v, want %+v", got, after)
	}
	wantError(t, mobileStream(), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.openPhoto(id, responder.access, "processed", true), http.StatusNotFound, "NOT_FOUND")
	headers := http.Header{}
	headers.Set("Cookie", session.cookie.Name+"="+session.cookie.Value)
	headers.Set("X-Staff-Media-Grant", staffGrant.Token)
	wantError(t, staff.request(http.MethodGet, staffAPIURL+path+"/stream", nil, headers), http.StatusNotFound, "NOT_FOUND")

	t.Run("old allow receipt reads the current block", func(t *testing.T) {
		if got := decode[mediaState](t, allowPhoto(), http.StatusOK); got != wantBlocked {
			t.Fatal("replaying the original allow receipt did not return the current block")
		}
		if got := f.readMediaDecisionEffects(t, id); got != after {
			t.Fatalf("old allow replay changed persisted moderation effects: got %+v, want %+v", got, after)
		}
	})
	t.Run("media decision replay requires current scope and fresh MFA", func(t *testing.T) {
		foreign := staff.staffRegion(t)
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", caseID, foreign)
		t.Cleanup(func() { f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", caseID, f.regionID) })
		wantError(t, allowPhoto(), http.StatusNotFound, "NOT_FOUND")
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", caseID, f.regionID)
		staff.expireRegionalStepUp(t, session)
		wantError(t, allowPhoto(), http.StatusForbidden, "STAFF_STEP_UP_REQUIRED")
	})
}

type mediaDecisionEffects struct {
	state                           mediaState
	mobile, staff, receipts, audits int
}

func (f photoFixture) readMediaDecisionEffects(t *testing.T, id string) mediaDecisionEffects {
	t.Helper()
	out := mediaDecisionEffects{state: mediaState{ID: id}}
	err := f.db.QueryRow(f.ctx, `SELECT m.processing_state,m.moderation_state,m.sensitivity,
		(SELECT count(*) FROM public.mobile_media_grants WHERE media_id=m.id),
		(SELECT count(*) FROM public.staff_media_grants WHERE media_id=m.id),
		(SELECT count(*) FROM public.staff_directory_requests WHERE result_id=m.id AND operation='moderate_media'),
		(SELECT count(*) FROM public.staff_audit_events WHERE target_id=m.id AND target_type='media' AND action='moderate')
		FROM public.case_media m WHERE m.id=$1`, id).
		Scan(&out.state.Processing, &out.state.Moderation, &out.state.Sensitivity, &out.mobile, &out.staff, &out.receipts, &out.audits)
	if err != nil {
		t.Fatalf("could not read synthetic media decision effects: %v", err)
	}
	return out
}

func (f photoFixture) failLateMediaDecisionAudit(t *testing.T) {
	t.Helper()
	// This can fail only after the block, both grant deletions and the new receipt.
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_media_decision_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.case_media m WHERE m.id=NEW.target_id
				AND m.processing_state='ready' AND m.moderation_state='blocked' AND m.sensitivity='prohibited'
				AND NOT EXISTS (SELECT 1 FROM public.mobile_media_grants WHERE media_id=m.id)
				AND NOT EXISTS (SELECT 1 FROM public.staff_media_grants WHERE media_id=m.id)
				AND (SELECT count(*) FROM public.staff_directory_requests
				     WHERE actor_id=NEW.actor_id AND result_id=m.id AND operation='moderate_media')=2
			) THEN
				RAISE EXCEPTION 'DEMO late media moderation audit failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_media_decision_audit()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_media_decision_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN (NEW.action='moderate' AND NEW.target_type='media' AND NEW.reason='DEMO block reviewed photo')
		EXECUTE FUNCTION public.demo_fail_media_decision_audit()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_media_decision_audit ON public.staff_audit_events") })
}

func testModerationBlocksInFlightPhoto(t *testing.T) {
	f := newPhotoFixture(t)
	caseID, owner := f.photoCase(t)
	payload := demoPhoto(t, color.RGBA{R: 160, B: 210, A: 255})
	upload := f.startUpload(t, caseID, owner, newID(t), "image/jpeg", len(payload))
	f.upload(t, upload, payload, "image/jpeg", http.StatusNoContent)
	item := f.completeUpload(t, upload.ID, owner, newID(t))
	if item.Processing != "queued" {
		t.Fatal("synthetic media did not begin queued")
	}
	f.exec(t, `UPDATE public.case_media SET processing_state='processing',lease_token=$2,
		lease_until=clock_timestamp()+interval '1 minute' WHERE id=$1`, item.ID, newID(t))
	staff, session := f.caseTestFixture.moderationStaff(t)
	block := map[string]string{"moderation_state": "blocked", "sensitivity": "prohibited", "reason": "DEMO block in-flight photo"}
	path := "/media/" + item.ID + "/decision"
	want := mediaState{ID: item.ID, Processing: "failed", Moderation: "blocked", Sensitivity: "prohibited"}
	if got := decode[mediaState](t, staff.staff(http.MethodPost, path, block, session, newID(t)), http.StatusOK); got != want {
		t.Fatalf("response did not reflect the trigger-adjusted row: got %+v, want %+v", got, want)
	}
	var fenced bool
	err := f.db.QueryRow(f.ctx, `SELECT processing_state='failed' AND lease_token IS NULL AND lease_until IS NULL
		FROM public.case_media WHERE id=$1`, item.ID).Scan(&fenced)
	if err != nil || !fenced {
		t.Fatal("blocking in-flight media did not fence the active lease")
	}
}
