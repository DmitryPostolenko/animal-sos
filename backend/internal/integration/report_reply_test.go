package integration

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
)

type manualReplyReceipt struct {
	ID      string    `json:"id"`
	State   string    `json:"state"`
	Created time.Time `json:"created_at"`
}

func testManualReportReply(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	admin, adjudicator := f.moderationStaff(t)
	scope := responderTestFixture{caseTestFixture: f, admin: admin}
	email, actor := admin.staffAccount(t)
	grant := scope.grantResponderReviewer(t, actor)
	operator, _, _ := admin.enrollStaff(t, email, actor)
	admin.expireRegionalStepUp(t, operator)

	report := decode[moderationReceipt](t, f.api(http.MethodPost, "/reports",
		reportBody("case", chat.item.ID), chat.assignee.access, newID(t)), http.StatusCreated)
	path := "/reports/" + report.ID
	decision := map[string]string{"action": "uphold", "reason": "DEMO adjudicate the complaint"}
	admin.staff(http.MethodPost, path+"/decision", decision, adjudicator, newID(t)).want(t, http.StatusOK)
	wantError(t, admin.staff(http.MethodPost, path+"/decision", decision, operator, newID(t)), http.StatusForbidden, "STAFF_STEP_UP_REQUIRED")

	const template, reason = "reports.action_taken", "DEMO confirm receipt of the reported issue"
	payload := json.RawMessage(`{"reason":"` + reason + `","message_key":"` + template + `"}`)
	normalized := json.RawMessage(`{"message_key":"` + template + `","reason":"  ` + reason + `  "}`)
	key := newID(t)
	postReply := func(body any, key string) response {
		return admin.staff(http.MethodPost, path+"/reply", body, operator, key)
	}
	reply := func() response { return postReply(payload, key) }
	wantError(t, admin.staff(http.MethodPost, path+"/reply", payload, staffCredentials{cookie: operator.cookie}, key),
		http.StatusForbidden, "CSRF_INVALID")

	type effects struct {
		notices, addressed, receipts, linked, audits, expectedReason, outbox int
	}
	readEffects := func(t *testing.T) effects {
		t.Helper()
		var e effects
		err := f.db.QueryRow(f.ctx, `SELECT
			(SELECT count(*) FROM public.moderation_notices WHERE report_id=r.id),
			(SELECT count(*) FROM public.moderation_notices WHERE report_id=r.id AND recipient_id=$3 AND message_key=$4),
			(SELECT count(*) FROM public.staff_directory_requests WHERE actor_id=$2 AND operation='reply_report'),
			(SELECT count(*) FROM public.staff_directory_requests q JOIN public.moderation_notices n ON q.result_id=n.id
			 WHERE q.actor_id=$2 AND q.operation='reply_report' AND n.report_id=r.id AND n.recipient_id=$3 AND n.message_key=$4),
			(SELECT count(*) FROM public.staff_audit_events WHERE actor_id=$2 AND action='send_reply' AND target_type='report' AND target_id=r.id),
			(SELECT count(*) FROM public.staff_audit_events
			 WHERE actor_id=$2 AND action='send_reply' AND target_type='report' AND target_id=r.id AND reason=$5),
			(SELECT count(*) FROM public.outbox_jobs o JOIN public.case_events ev ON o.event_id=ev.id WHERE ev.case_id=r.case_id)
			FROM public.reports r WHERE r.id=$1`, report.ID, actor, chat.assignee.id, template, reason).
			Scan(&e.notices, &e.addressed, &e.receipts, &e.linked, &e.audits, &e.expectedReason, &e.outbox)
		if err != nil {
			t.Fatal("could not inspect effects of the synthetic manual reply")
		}
		return e
	}
	before := effects{notices: 1, outbox: readEffects(t).outbox} // The original automatic decision notice.
	expectEffects := func(t *testing.T, want effects) {
		t.Helper()
		if got := readEffects(t); got != want {
			t.Fatalf("manual reply effects: got %+v, want %+v", got, want)
		}
	}
	expectEffects(t, before)

	t.Run("late audit failure rolls back the manual notice and receipt", func(t *testing.T) {
		f.caseDDL(t, `CREATE FUNCTION public.demo_fail_report_reply_audit() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF EXISTS (
					SELECT 1 FROM public.moderation_notices n JOIN public.staff_directory_requests q ON q.result_id=n.id
					JOIN public.reports r ON r.id=n.report_id AND r.reporter_id=n.recipient_id
					WHERE r.id=NEW.target_id AND n.message_key='reports.action_taken'
					AND q.actor_id=NEW.actor_id AND q.operation='reply_report'
				) THEN
					RAISE EXCEPTION 'DEMO late report reply audit failure';
				END IF;
				RETURN NEW;
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_report_reply_audit()") })
		f.caseDDL(t, `CREATE TRIGGER demo_fail_report_reply_audit BEFORE INSERT ON public.staff_audit_events
			FOR EACH ROW WHEN (NEW.action='send_reply' AND NEW.target_type='report')
			EXECUTE FUNCTION public.demo_fail_report_reply_audit()`)
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_report_reply_audit ON public.staff_audit_events") })
		wantError(t, reply(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		expectEffects(t, before)
	})

	first, again := race(reply)
	receipt := decode[manualReplyReceipt](t, first, http.StatusAccepted)
	if receipt.ID == "" || receipt.State != "queued" || receipt.Created.IsZero() {
		t.Fatal("manual reply omitted its notice receipt")
	}
	assertCaseFields(t, decode[caseObject](t, first, http.StatusAccepted), "id", "state", "created_at")
	assertCaseNoStore(t, first)
	wantReceipt := func(t *testing.T, res response) {
		t.Helper()
		got := decode[manualReplyReceipt](t, res, http.StatusAccepted)
		if got.ID != receipt.ID || got.State != receipt.State || !got.Created.Equal(receipt.Created) {
			t.Fatal("manual reply replay did not return the original notice receipt")
		}
	}
	wantReceipt(t, again)
	done := effects{notices: 2, addressed: 1, receipts: 1, linked: 1, audits: 1, expectedReason: 1, outbox: before.outbox}
	expectEffects(t, done)
	var recipient string
	if err := f.db.QueryRow(f.ctx, "SELECT recipient_id FROM public.moderation_notices WHERE id=$1 AND report_id=$2",
		receipt.ID, report.ID).Scan(&recipient); err != nil || recipient != chat.assignee.id || recipient == chat.reporter.id {
		t.Fatal("manual reply receipt did not identify a notice to the complaint reporter")
	}
	t.Run("replay uses the normalized reason and rejects a different one", func(t *testing.T) {
		wantReceipt(t, postReply(normalized, key))
		changed := map[string]string{"message_key": template, "reason": "DEMO a different operational reason"}
		wantError(t, postReply(changed, key), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
		expectEffects(t, done)
	})
	t.Run("only the complaint reporter can read the projected manual notice", func(t *testing.T) {
		if _, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Moderation(f.ctx); err != nil {
			t.Fatalf("could not project the synthetic manual notice: %v", err)
		}
		var id string
		var pushJobs int
		err := f.db.QueryRow(f.ctx, `SELECT n.id,(SELECT count(*) FROM public.outbound_push_jobs WHERE notification_id=n.id)
			FROM public.in_app_notifications n WHERE n.event_id=$1 AND n.report_id=$2 AND n.recipient_id=$3`,
			receipt.ID, report.ID, chat.assignee.id).Scan(&id, &pushJobs)
		if err != nil || pushJobs != 0 {
			t.Fatal("the manual notice did not project exclusively to the in-app inbox")
		}
		notice := "/notifications/" + id
		safe := decode[caseObject](t, f.api(http.MethodGet, notice, nil, chat.assignee.access, ""), http.StatusOK)
		assertCaseFields(t, safe, "id", "type", "case_id", "report_id", "created_at", "read_at", "report_reply_key")
		if string(safe["type"]) != `"report_reply"` || string(safe["case_id"]) != "null" ||
			string(safe["report_id"]) != `"`+report.ID+`"` || string(safe["report_reply_key"]) != `"`+template+`"` {
			t.Fatal("the private manual notice had an incorrect inbox projection")
		}
		wantError(t, f.api(http.MethodGet, notice, nil, chat.reporter.access, ""), http.StatusNotFound, "NOT_FOUND")
	})
	t.Run("replay preserves the receipt after the template becomes ineligible", func(t *testing.T) {
		f.api(http.MethodPost, path+"/appeal", map[string]string{"explanation": "DEMO reopen the complaint"},
			chat.assignee.access, newID(t)).want(t, http.StatusCreated)
		reopen := map[string]string{"action": "reopen_review", "reason": "DEMO reconsider the complaint"}
		admin.staff(http.MethodPost, path+"/appeal/decision", reopen, adjudicator, newID(t)).want(t, http.StatusOK)
		wantReceipt(t, reply())
		wantError(t, postReply(payload, newID(t)), http.StatusConflict, "TRANSITION_NOT_ALLOWED")
		expectEffects(t, done)
	})
	t.Run("replay requires the operator current scope", func(t *testing.T) {
		scope.regionID = admin.staffRegion(t)
		scope.grantResponderReviewer(t, actor)
		f.exec(t, "UPDATE public.staff_grants SET revoked_at=clock_timestamp() WHERE id=$1", grant)
		wantError(t, reply(), http.StatusNotFound, "NOT_FOUND")
		expectEffects(t, done)
	})
}
