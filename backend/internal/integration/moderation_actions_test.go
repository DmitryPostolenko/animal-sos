package integration

import (
	"net/http"
	"net/url"
	"os"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications"
)

func TestModerationActionsIntegration(t *testing.T) {
	if os.Getenv("ASOS_MODERATION_ACTIONS") != "1" {
		t.Skip("requires the disposable API, staff API, PostGIS and Mailpit")
	}
	t.Run("restrict preserves coordination and hide transfers it to an operator", testCaseModeration)
	t.Run("restrict holds an ordinary assignment without granting private access", testRestrictedOrdinaryAssignment)
	t.Run("hidden message cannot escape through polling, replay or inbox", testMessageModeration)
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
	path := chat.path + "/moderation"
	restrict := map[string]string{"action": "restrict", "reason": "DEMO review a safety report"}
	key := newID(t)
	restricted := decode[staffVisibilityState](t, staff.staffLifecycleCommand(path, restrict, session, key, 2), http.StatusOK)
	if restricted.Status != "accepted" || restricted.Visibility != "restricted" || restricted.Moderation != "under_review" || restricted.Version != 3 {
		t.Fatal("restriction did not keep the current coordination")
	}
	staff.staffLifecycleCommand(path, restrict, session, key, 2).want(t, http.StatusOK)
	wantError(t, chat.api(http.MethodGet, chat.path, nil, "", ""), http.StatusNotFound, "NOT_FOUND")
	chat.list(chat.assignee, "").want(t, http.StatusOK)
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
	t.Run("visibility replay requires current scope and fresh MFA", func(t *testing.T) {
		foreignRegion := staff.staffRegion(t)
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, foreignRegion)
		t.Cleanup(func() { f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID) })
		wantError(t, hideCase(), http.StatusNotFound, "NOT_FOUND")
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID)
		staff.expireRegionalStepUp(t, session)
		wantError(t, hideCase(), http.StatusForbidden, "STAFF_STEP_UP_REQUIRED")
	})
}

func testMessageModeration(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	staff, session := f.moderationStaff(t)
	command := caseMessageCommand{chat.assignment, newID(t), "DEMO chat to be hidden"}
	key := newID(t)
	message := chat.send(t, command, chat.reporter, key)
	visible := assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)
	var job string
	err := f.db.QueryRow(f.ctx, `SELECT j.id FROM public.outbox_jobs j
		JOIN public.case_messages m ON m.event_id=j.event_id WHERE m.id=$1 AND j.kind='case_message'`, message.ID).Scan(&job)
	if err != nil {
		t.Fatal("message delivery job is missing")
	}
	f.deliverNotice(t, job)
	inboxID := f.noticeID(t, job, chat.assignee.id)
	path := "/messages/" + message.ID + "/moderation"
	staff.staff(http.MethodPost, path, map[string]string{"action": "hide", "reason": "DEMO moderation"}, session, newID(t)).want(t, http.StatusOK)
	wantError(t, chat.list(chat.assignee, "?after_cursor="+url.QueryEscape(visible.After)), http.StatusBadRequest, "VALIDATION_FAILED")
	hidden := assertMessagePage(t, chat.list(chat.assignee, ""))
	wantError(t, chat.post(command, chat.reporter, key), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.api(http.MethodGet, "/notifications/"+inboxID, nil, chat.assignee.access, ""), http.StatusNotFound, "NOT_FOUND")
	staff.staff(http.MethodPost, path, map[string]string{"action": "restore", "reason": "DEMO review complete"}, session, newID(t)).want(t, http.StatusOK)
	wantError(t, chat.list(chat.assignee, "?after_cursor="+url.QueryEscape(hidden.After)), http.StatusBadRequest, "VALIDATION_FAILED")
	assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)
	chat.post(command, chat.reporter, key).want(t, http.StatusCreated)
	staff.staff(http.MethodPost, path, map[string]string{"action": "remove", "reason": "DEMO confirmed violation"}, session, newID(t)).want(t, http.StatusOK)
	wantError(t, staff.staff(http.MethodPost, path, map[string]string{"action": "restore", "reason": "DEMO denied"}, session, newID(t)),
		http.StatusConflict, "TRANSITION_NOT_ALLOWED")
	assertMessagePage(t, chat.list(chat.assignee, ""))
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
	if _, err := notifications.Outbox(f.db).Moderation(f.ctx); err != nil {
		t.Fatalf("warning projection failed: %v", err)
	}
	if count, err := notifications.Outbox(f.db).Moderation(f.ctx); err != nil || count != 0 {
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

	suspend := map[string]string{"status": "suspended", "reason": "DEMO scoped suspension"}
	staff.staff(http.MethodPost, path+"/status", suspend, session, newID(t)).want(t, http.StatusOK)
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

	responderPath := "/users/" + chat.assignee.id + "/status"
	chat.assignmentCommand(chat.path+"/claim", nil, chat.assignee.access, newID(t), 3).want(t, http.StatusOK)
	staff.staff(http.MethodPost, responderPath, suspend, session, newID(t)).want(t, http.StatusOK)
	staff.staff(http.MethodPost, responderPath, map[string]string{"status": "active", "reason": "DEMO regional restoration"},
		session, newID(t)).want(t, http.StatusOK)
	f.api(http.MethodGet, "/me", nil, chat.assignee.access, "").want(t, http.StatusUnauthorized)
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
	if _, err := notifications.Outbox(f.db).Moderation(f.ctx); err != nil {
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
	t.Run("block prevents eligible previews and reapproval", testModerationBlocksEligiblePreview)
	t.Run("block revokes an active responder stream", testModerationBlocksActivePhotoStream)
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
	staff.staff(http.MethodPost, path+"/decision", allow, session, newID(t)).want(t, http.StatusOK)
	grant := decode[mobilePhotoAccess](t, f.openPhoto(id, responder.access, "processed", true), http.StatusOK)
	if grant.Kind != "authorized_stream" || grant.Path != "/api/v1"+path+"/stream" {
		t.Fatal("restricted media did not use the authorized stream")
	}
	assertPhotoBytes(t, f.api(http.MethodGet, path+"/stream", nil, responder.access, ""))

	block := map[string]string{"moderation_state": "blocked", "sensitivity": "prohibited", "reason": "DEMO block reviewed photo"}
	staff.staff(http.MethodPost, path+"/decision", block, session, newID(t)).want(t, http.StatusOK)
	wantError(t, f.api(http.MethodGet, path+"/stream", nil, responder.access, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.openPhoto(id, responder.access, "processed", true), http.StatusNotFound, "NOT_FOUND")
}
