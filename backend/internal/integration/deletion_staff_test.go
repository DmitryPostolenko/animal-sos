package integration

import (
	"net/http"
	"os"
	"testing"
	"time"
)

func TestStaffDeletionIntegration(t *testing.T) {
	if os.Getenv("ASOS_STAFF_DELETION") != "1" {
		t.Skip("requires disposable PostGIS, Mailpit and the staff API")
	}
	f := newCaseTestFixture(t, true)
	staff := staffAuthFixture{fixture: f.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN")}
	email, id := staff.staffAccount(t)
	f.exec(t, "INSERT INTO public.staff_grants (account_id,role) VALUES ($1,'admin')", id)
	administrator, factor, _ := staff.enrollStaff(t, email, id)
	f.exec(t, "UPDATE public.staff_sessions SET step_up_until=NULL WHERE account_id=$1", id)
	regional, moderator := f.moderationStaff(t)

	chat, pushRecipient := f.assignedPushChat(t)
	path := chat.path + "/deletion-request"
	body := map[string]any{"confirm": true, "reason": "DEMO confirmed case removal"}
	key := newID(t)
	wantError(t, regional.staffLifecycleCommand(path, body, moderator, key, 2), 403, "ACCESS_DENIED")
	wantError(t, staff.staffLifecycleCommand(path, body, administrator, key, 2), 403, "STAFF_STEP_UP_REQUIRED")
	staff.regionalStepUp(t, administrator, factor)
	wantError(t, staff.staff(http.MethodPost, path, body, administrator, key), 428, "VERSION_REQUIRED")
	wantError(t, staff.staffLifecycleCommand(path, body, administrator, key, 1), 409, "VERSION_CONFLICT")
	if !t.Run("late journal failure restores the original delivery lease", func(t *testing.T) {
		chat.testDeletionJobRetirement(t, pushRecipient, func() response {
			return staff.staffLifecycleCommand(path, body, administrator, key, 2)
		})
	}) {
		return
	}
	wantError(t, f.api(http.MethodGet, chat.path, nil, chat.reporter.access, ""), 404, "NOT_FOUND")
	wantError(t, chat.list(chat.assignee, ""), 404, "NOT_FOUND")
	var recorded bool
	err := f.db.QueryRow(f.ctx, `SELECT count(*)=1 AND bool_and(actor_id IS NOT DISTINCT FROM $2::uuid)
 FROM public.case_events WHERE case_id=$1 AND type='assignment_released'`, chat.item.ID, id).Scan(&recorded)
	if err != nil || !recorded {
		t.Fatal("staff deletion must retain the acting administrator on exactly one release")
	}
	if f.operatorTaskCount(t, chat.item.ID, "assignment_handoff") != 1 ||
		f.operatorTaskCount(t, chat.item.ID, "account_deletion_review") != 1 {
		t.Fatal("case deletion failed to record the operator handoff")
	}

	f.testDeletionReviewTaskGuards(t, func(caseID, key string, version int) response {
		return staff.staffLifecycleCommand("/cases/"+caseID+"/deletion-request", body, administrator, key, version)
	})

	active := f.assignedRecipientErasureChat(t)
	path = "/users/" + active.assignee.id + "/deletion-request"
	key = newID(t)
	body["reason"] = "DEMO confirmed account removal"
	wantError(t, regional.staff(http.MethodPost, path, body, moderator, key), 403, "ACCESS_DENIED")
	if !t.Run("late account journal failure rolls back the recipient inbox cascade", func(t *testing.T) {
		active.testRecipientInboxErasure(t, staff, func() response {
			return staff.staff(http.MethodPost, path, body, administrator, key)
		})
	}) {
		return
	}
	body["reason"] = "DEMO changed request"
	wantError(t, staff.staff(http.MethodPost, path, body, administrator, key), 409, "IDEMPOTENCY_KEY_REUSED")
	wantError(t, f.api(http.MethodGet, "/me", nil, active.assignee.access, ""), 401, "AUTH_REQUIRED")
	f.api(http.MethodGet, active.path, nil, "", "").want(t, 200)
	if f.operatorTaskCount(t, active.item.ID, "assignment_handoff") != 1 {
		t.Fatal("deleting an active assignee must leave the open case and an operator handoff")
	}

	t.Run("departing former assignee invalidates the retained reporter history", func(t *testing.T) {
		f.testErasureHistoricalChat(t, func(id, key string) response {
			return staff.staff(http.MethodPost, "/users/"+id+"/deletion-request",
				map[string]any{"confirm": true, "reason": "DEMO confirmed historical responder removal"}, administrator, key)
		})
	})

	var audited int
	if err := f.db.QueryRow(f.ctx, `SELECT count(*) FROM public.staff_audit_events
		WHERE actor_id=$1 AND action='request_deletion' AND target_id IN ($2,$3)`, id, chat.item.ID, active.assignee.id).
		Scan(&audited); err != nil || audited != 2 {
		t.Fatal("confirmed deletions must keep one audit record each")
	}
}

func TestDeletionWorkerCompose(t *testing.T) {
	if os.Getenv("ASOS_DELETION_WORKER") != "1" {
		t.Skip("requires a disposable Compose stack with the cleanup worker enabled")
	}
	f := newCaseTestFixture(t, true)
	email := demoEmail(t)
	owner := f.signIn(t, email, "")
	ch, code := f.deletionMail(t, email, myChallengePath, owner.Access)
	receipt := f.confirmAccount(myConfirmationPath, owner.Access, ch.ID, code)
	assertDeletionReceipt(t, receipt)
	job := decode[struct {
		ID string `json:"id"`
	}](t, receipt, http.StatusAccepted)

	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		var state, accountState string
		var originalAddressPresent bool
		err := f.db.QueryRow(f.ctx, `SELECT j.status,a.status,a.email=$2 FROM public.deletion_jobs j
			JOIN public.identity_accounts a ON a.id=j.account_id WHERE j.id=$1`, job.ID, email).
			Scan(&state, &accountState, &originalAddressPresent)
		if err != nil {
			t.Fatal("could not load the synthetic job status")
		}
		if state == "completed" {
			if accountState != "deleted" || originalAddressPresent {
				t.Fatal("worker completed without anonymizing the synthetic account")
			}
			return
		}
		select {
		case <-deadline.C:
			t.Fatal("cleanup worker did not complete the synthetic erasure")
		case <-ticker.C:
		}
	}
}
