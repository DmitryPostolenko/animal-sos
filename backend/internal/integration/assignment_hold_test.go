package integration

import (
	"net/http"
	"testing"
)

func testHeldPhoneWithdrawal(t *testing.T) {
	f := newCaseTestFixture(t, true)
	admin, staff := f.moderationStaff(t)
	chat, _ := f.ordinaryAssignment(t)
	patch := func(body any, key, version string) response {
		return f.patchCase(chat.path, body, chat.reporter.access, key, version)
	}
	moderate := func(action string, version int) {
		t.Helper()
		body := map[string]string{"action": action, "reason": "DEMO review of an existing assignment"}
		admin.staffLifecycleCommand(chat.path+"/moderation", body, staff, newID(t), version).want(t, http.StatusOK)
	}
	const phone = "+12025550123"
	grant := map[string]any{"contact_sharing": map[string]any{
		"phone": phone, "share_with_assignee": true, "assignment_id": chat.assignment,
	}}
	grantKey := newID(t)
	patch(grant, grantKey, `"2"`).want(t, http.StatusOK)
	assigneeView := func() response { return f.api(http.MethodGet, chat.path, nil, chat.assignee.access, "") }
	if caseString(decode[caseObject](t, assigneeView(), http.StatusOK), "reporter_phone") != phone {
		t.Fatal("the current assignee did not receive the initial phone grant")
	}
	moderate("restrict", 3)
	task := f.reviewTask(t, admin, staff, chat.item.ID, "assignment_hold", "open")
	wantError(t, assigneeView(), http.StatusNotFound, "NOT_FOUND")
	before := f.readCaseUpdateFacts(t, chat.item.ID)
	clearContact := map[string]any{"phone": nil, "share_with_assignee": false}
	for _, rejected := range []map[string]any{
		grant,
		{"contact_sharing": map[string]any{"phone": phone, "share_with_assignee": false}},
		{"contact_sharing": clearContact, "reporter_is_nearby": false},
	} {
		wantError(t, patch(rejected, newID(t), `"4"`), http.StatusConflict, "CASE_REASSIGNMENT_REQUIRED")
	}
	if f.readCaseUpdateFacts(t, chat.item.ID) != before {
		t.Fatal("a mixed edit or a new contact grant changed the held case")
	}
	clear := map[string]any{"contact_sharing": clearContact}
	key := newID(t)
	for range 2 {
		cleared := decode[caseObject](t, patch(clear, key, `"4"`), http.StatusOK)
		if string(cleared["reporter_phone"]) != "null" || caseString(cleared, "coordination_review") != "assignment_hold" {
			t.Fatal("phone withdrawal must leave the hold active")
		}
	}
	after := f.readCaseUpdateFacts(t, chat.item.ID)
	if after.Version != before.Version+1 || after.Keys != before.Keys+1 || after.Events != before.Events+1 ||
		f.reviewTask(t, admin, staff, chat.item.ID, "assignment_hold", "open") != task {
		t.Fatal("withdrawal replay wrote multiple edits or replaced the hold")
	}
	assertCleanupDB(t, f, "withdrawal must remove both the number and assignment consent", `
		SELECT EXISTS (SELECT 1 FROM public.case_assignments a JOIN public.case_private_details d USING (case_id)
			WHERE a.id=$1 AND a.ended_at IS NULL AND NOT a.share_reporter_phone AND d.reporter_phone IS NULL)`, chat.assignment)
	wantError(t, assigneeView(), http.StatusNotFound, "NOT_FOUND")
	moderate("restore", 5)
	replay := decode[caseObject](t, patch(grant, grantKey, `"2"`), http.StatusOK)
	if string(replay["reporter_phone"]) != "null" ||
		assertPrivateAssignmentResponse(t, assigneeView(), chat.item, chat.assignee.id, 6) != chat.assignment {
		t.Fatal("restoring the original assignment or replaying the old grant restored withdrawn contact")
	}
}

func (chat caseMessageFixture) checkAssignmentHold(t *testing.T, admin staffAuthFixture, staff staffCredentials, claimKey string) {
	t.Helper()
	id := chat.item.ID
	message := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO ordinary assignment"}, chat.reporter, newID(t))
	assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)
	before := chat.readCaseVisibilityEffects(t, id)
	change := func(action string, version int) func() response {
		key := newID(t)
		body := map[string]string{"action": action, "reason": "DEMO ordinary assignment review"}
		return func() response {
			return admin.staffLifecycleCommand(chat.path+"/moderation", body, staff, key, version)
		}
	}
	restrict := change("restrict", 2)
	t.Run("a late restriction failure leaves the assignment accessible without a hold", func(t *testing.T) {
		chat.failLateHoldAudit(t)
		wantError(t, restrict(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if chat.readCaseVisibilityEffects(t, id) != before || chat.operatorTaskCount(t, id, "assignment_hold") != 0 {
			t.Fatal("late audit failure left a hold, case change or receipt")
		}
		chat.assertReporterReview(t, id, chat.reporter.access, "assigned", "")
		assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)
	})

	other := chat.newAssignmentResponder(t, chat.publication.Location)
	restricted := chat.restrictBeforeClaim(t, restrict, other)
	if restricted.Status != "accepted" || restricted.Visibility != "restricted" || restricted.Version != 3 ||
		decode[staffVisibilityState](t, restrict(), http.StatusOK) != restricted {
		t.Fatal("restriction replay changed the accepted case")
	}
	held := chat.readCaseVisibilityEffects(t, id)
	if held.assignment != chat.assignment || held.publicPosition != "" || held.generation != before.generation ||
		held.receipts != before.receipts+1 || held.writes != before.writes+1 || held.jobs != before.jobs ||
		chat.operatorTaskCount(t, id, "assignment_hold") != 1 {
		t.Fatal("restriction and replay must retain the primary slot and create one hold without rematching")
	}
	task := chat.reviewTask(t, admin, staff, id, "assignment_hold", "open")
	open := chat.readTaskResolutionEffects(t, task)
	reason := map[string]string{"reason": "DEMO attempt to close an active hold"}
	wantError(t, admin.staff(http.MethodPost, "/operator-tasks/"+task+"/resolve", reason, staff, newID(t)),
		http.StatusConflict, "TRANSITION_NOT_ALLOWED")
	if chat.readTaskResolutionEffects(t, task) != open {
		t.Fatal("manual resolution consumed the open hold or wrote a receipt")
	}
	assertHeld := func(t *testing.T) {
		t.Helper()
		chat.assertReporterReview(t, id, chat.reporter.access, "assigned", "assignment_hold")
		wantError(t, chat.api(http.MethodGet, chat.path, nil, chat.assignee.access, ""), http.StatusNotFound, "NOT_FOUND")
		wantError(t, chat.list(chat.assignee, ""), http.StatusNotFound, "NOT_FOUND")
		wantError(t, chat.assignmentCommand(chat.path+"/claim", nil, chat.assignee.access, claimKey, 1), http.StatusNotFound, "NOT_FOUND")
		chat.assertAssignmentLists(t, chat.assignee, chat.item, assignmentFacts{})
	}
	assertHeld(t)

	restore := change("restore", 3)
	t.Run("a late restore failure keeps the hold open and the private grant revoked", func(t *testing.T) {
		chat.failLateHoldAudit(t)
		wantError(t, restore(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if chat.readCaseVisibilityEffects(t, id) != held || chat.readTaskResolutionEffects(t, task) != open {
			t.Fatal("late restore failure changed visibility or retired the task")
		}
		assertHeld(t)
	})

	restored := decode[staffVisibilityState](t, restore(), http.StatusOK)
	if restored.Status != "accepted" || restored.Visibility != "listed" || restored.Version != 4 ||
		decode[staffVisibilityState](t, restore(), http.StatusOK) != restored ||
		decode[staffVisibilityState](t, restrict(), http.StatusOK) != restored {
		t.Fatal("restore or replay failed to return the current assignment state")
	}
	if chat.reviewTask(t, admin, staff, id, "assignment_hold", "resolved") != task ||
		chat.operatorTaskCount(t, id, "assignment_hold") != 1 {
		t.Fatal("restore should retire only the original hold")
	}
	chat.assertReporterReview(t, id, chat.reporter.access, "assigned", "")
	detail := chat.api(http.MethodGet, chat.path, nil, chat.assignee.access, "")
	if assertPrivateAssignmentResponse(t, detail, chat.item, chat.assignee.id, 4) != chat.assignment {
		t.Fatal("restore replaced the ordinary assignment instead of restoring access")
	}
	assertMessagePage(t, chat.list(chat.assignee, ""), message.ID)

	// A second incident in the same dispatch generation needs a new review.
	change("restrict", 4)().want(t, http.StatusOK)
	next := chat.reviewTask(t, admin, staff, id, "assignment_hold", "open")
	if next == task || chat.readTaskResolutionEffects(t, next).dispatchGeneration != before.generation {
		t.Fatal("a second hold reused the old task or changed dispatch generation")
	}
	chat.checkHeldReplacement(t, admin, staff, other, next)
}

func (chat caseMessageFixture) checkHeldReplacement(t *testing.T, admin staffAuthFixture, staff staffCredentials, other responderActor, task string) {
	t.Helper()
	// Staff can appoint an eligible responder without relisting the case.
	// Neither status nor dispatch generation changes when the grant changes.
	id := chat.item.ID
	before := chat.readLifecycleFacts(t, id)
	body := map[string]any{
		"responder_id": other.id, "replace_active_assignment": true, "reason": "DEMO reviewed replacement",
	}
	key := newID(t)
	for range 2 {
		reply := admin.staffLifecycleCommand(chat.path+"/assign", body, staff, key, before.version)
		view := decode[staffVisibilityState](t, reply, http.StatusOK)
		if view.Status != "accepted" || view.Visibility != "restricted" {
			t.Fatal("staff replacement relisted the case or changed the accepted status")
		}
	}
	after := chat.readLifecycleFacts(t, id)
	if after.activeAssignments != 1 || after.activeAssignment == chat.assignment || after.version != before.version+1 ||
		after.dispatch != before.dispatch || chat.readTaskResolutionEffects(t, task).resolvedAt == "" ||
		chat.operatorTaskCount(t, id, "assignment_hold") != 2 {
		t.Fatal("replacement must retire the second hold and keep one active grant in the same dispatch")
	}
	chat.assertReporterReview(t, id, chat.reporter.access, "assigned", "")
	wantError(t, chat.list(chat.assignee, ""), http.StatusNotFound, "NOT_FOUND")
	detail := chat.api(http.MethodGet, chat.path, nil, other.access, "")
	if assertPrivateAssignmentResponse(t, detail, chat.item, other.id, after.version) != after.activeAssignment {
		t.Fatal("approved replacement did not receive the current grant")
	}
	// The new grant must not expose the prior assignment's conversation.
	assertMessagePage(t, chat.list(other, ""))

	// Staff may end the replacement without allowing public matching.
	// The operator must still have a current review after the old hold closes.
	releaseKey := newID(t)
	for range 2 {
		admin.staffLifecycleCommand(chat.path+"/release", map[string]string{"reason": "DEMO operator change"}, staff, releaseKey, after.version).want(t, http.StatusOK)
	}
	chat.reviewTask(t, admin, staff, id, "restricted_review", "open")
	if chat.operatorTaskCount(t, id, "voluntary_release") != 0 || chat.operatorTaskCount(t, id, "restricted_review") != 1 {
		t.Fatal("staff release must keep exactly one restricted review and no voluntary notice")
	}
	chat.assertReporterReview(t, id, chat.reporter.access, "not_evaluated", "restricted_review")
}

func (chat caseMessageFixture) restrictBeforeClaim(t *testing.T, restrict func() response, other responderActor) staffVisibilityState {
	t.Helper()
	key := newID(t)
	// Queue the moderator first, then witness a second responder waiting
	// behind the moderator on this case before releasing the leading lock.
	gate := chat.holdBlockCase(t, chat.item.ID)
	defer gate.Rollback(chat.ctx)
	restricted, claimed := make(chan response, 1), make(chan response, 1)
	go func() { restricted <- restrict() }()
	writer := chat.waitForBlockProbe(t, gate.Conn().PgConn().PID(), restricted)
	go func() { claimed <- chat.assignmentCommand(chat.path+"/claim", nil, other.access, key, 2) }()
	chat.waitForBlockProbe(t, writer, claimed)
	if err := gate.Commit(chat.ctx); err != nil {
		t.Fatal("could not release the leading case lock")
	}
	result := decode[staffVisibilityState](t, <-restricted, http.StatusOK)
	wantError(t, <-claimed, http.StatusNotFound, "NOT_FOUND")
	assertCleanupDB(t, chat.caseTestFixture, "concurrent claim left an assignment or receipt", `
		SELECT (SELECT count(*)=1 FROM public.case_assignments WHERE case_id=$1)
			AND NOT EXISTS (SELECT 1 FROM public.idempotency_records WHERE case_id=$1 AND account_id=$2 AND operation='case.claim')`,
		chat.item.ID, other.id)
	return result
}

func (f caseTestFixture) failLateHoldAudit(t *testing.T) {
	t.Helper()
	// Only fail once both the task change and Staff receipt are visible
	// inside the same transaction, before returning its private projection.
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_hold_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.cases c JOIN public.operator_tasks task ON task.case_id=c.id AND task.region_id=c.region_id
				JOIN public.case_assignments a ON a.case_id=c.id AND a.ended_at IS NULL
				JOIN public.case_events e ON e.case_id=c.id AND e.created_at=c.updated_at AND e.type='case_moderated'
				WHERE c.id=NEW.target_id AND c.status='accepted' AND task.kind='assignment_hold'
				  AND ((c.visibility='restricted' AND c.version=3 AND task.resolved_at IS NULL)
				    OR (c.visibility='listed' AND c.version=4 AND task.resolved_at IS NOT NULL))
				  AND (SELECT count(*) FROM public.staff_directory_requests q WHERE q.result_id=c.id
				      AND q.actor_id=NEW.actor_id AND q.operation='moderate_case')=c.version-2
			) THEN
				RAISE EXCEPTION 'DEMO late assignment hold failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_hold_audit()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_hold_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN (NEW.action='read_private' AND NEW.target_type='case')
		EXECUTE FUNCTION public.demo_fail_hold_audit()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_hold_audit ON public.staff_audit_events") })
}
