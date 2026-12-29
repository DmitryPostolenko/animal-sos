package integration

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"
)

func testReportMessageAccess(t *testing.T) {
	f := newCaseTestFixture(t, true)
	chat := f.assignedChat(t)
	staff, session := f.moderationStaff(t)
	send := func(text string) caseMessageView {
		return chat.send(t, caseMessageCommand{chat.assignment, newID(t), text}, chat.reporter, newID(t))
	}
	other := send("DEMO neighboring item")
	item := send("DEMO target item")
	submit := func(kind, id string) string {
		body := reportBody(kind, id)
		delete(body, "explanation")
		r := f.api(http.MethodPost, "/reports", body, chat.assignee.access, newID(t))
		return "/reports/" + decode[moderationReceipt](t, r, http.StatusCreated).ID
	}
	report := submit("message", item.ID)
	path := report + "/message/access"
	const reason = "Check complaint evidence"
	read := func() response {
		return staff.staff(http.MethodPost, path, map[string]string{"reason": "  " + reason + "  "}, session, "")
	}
	checkPrivate := func(reply response) {
		t.Helper()
		for _, msg := range []caseMessageView{item, other} {
			if bytes.Contains(reply.body, []byte(msg.Text)) {
				t.Fatal("private message in queue, detail or denied response")
			}
		}
	}
	allowed := func() {
		t.Helper()
		reply := read()
		assertCaseFields(t, decode[caseObject](t, reply, http.StatusOK), "message_id", "plain_text", "sent_at")
		message := decode[struct {
			ID   string    `json:"message_id"`
			Text string    `json:"plain_text"`
			Sent time.Time `json:"sent_at"`
		}](t, reply, http.StatusOK)
		if message.ID != item.ID || message.Text != item.Text || !message.Sent.Equal(item.SentAt) ||
			!strings.Contains(reply.header.Get("Cache-Control"), "no-store") {
			t.Fatal("expected precisely the targeted, non-cacheable message")
		}
	}
	checkAudit := func(want int) {
		t.Helper()
		var count int
		var leaked bool
		err := f.db.QueryRow(f.ctx, `SELECT
			count(*) FILTER (WHERE action='read_private' AND target_type='message'
			    AND target_id=$1 AND region_id=$2 AND actor_id IS NOT NULL AND reason=$3),
			coalesce(bool_or(strpos(row_to_json(a)::text,$4)>0 OR strpos(row_to_json(a)::text,$5)>0),false)
			FROM public.staff_audit_events a`, item.ID, f.regionID, reason, item.Text, other.Text).Scan(&count, &leaked)
		if err != nil || count != want || leaked {
			t.Fatal("unexpected message access audit count, reason, scope or private data")
		}
	}

	for _, route := range []string{"/reports?target_type=message", report} {
		reply := staff.staff(http.MethodGet, route, nil, session, "")
		reply.want(t, http.StatusOK)
		checkPrivate(reply)
	}
	for _, body := range []map[string]string{{}, {"reason": " "}, {"reason": reason, "message_id": other.ID}} {
		wantError(t, staff.staff(http.MethodPost, path, body, session, ""), 400, "VALIDATION_FAILED")
	}
	input := map[string]string{"reason": reason}
	noCSRF := staffCredentials{cookie: session.cookie}
	wantError(t, staff.staff(http.MethodPost, path, input, noCSRF, ""), 403, "CSRF_INVALID")
	wrongKind := submit("case", chat.item.ID)
	wantError(t, staff.staff(http.MethodPost, wrongKind+"/message/access", input, session, ""), 404, "NOT_FOUND")
	t.Run("withhold the message on audit failure", func(t *testing.T) {
		f.caseDDL(t, `ALTER TABLE public.staff_audit_events ADD CONSTRAINT demo_block_message_read
			CHECK (action <> 'read_private' OR target_type <> 'message') NOT VALID`)
		t.Cleanup(func() { f.caseDDL(t, "ALTER TABLE public.staff_audit_events DROP CONSTRAINT demo_block_message_read") })
		reply := read()
		checkPrivate(reply)
		wantError(t, reply, 503, "PROVIDER_UNAVAILABLE")
	})
	checkAudit(0)
	allowed()
	allowed()
	checkAudit(2)

	t.Run("a prior read does not authorize an action in a different region", func(t *testing.T) {
		foreign := staff.staffRegion(t)
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, foreign)
		t.Cleanup(func() { f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", chat.item.ID, f.regionID) })
		reply := read()
		checkPrivate(reply)
		wantError(t, reply, 404, "NOT_FOUND")
		hide := map[string]string{"action": "hide", "reason": reason}
		wantError(t, staff.staff(http.MethodPost, "/messages/"+item.ID+"/moderation", hide, session, newID(t)), 404, "NOT_FOUND")
		if f.readMessageSanctionEffects(t, item.ID).state != "visible" {
			t.Fatal("lost scope still permitted a sanction")
		}
	})
	checkAudit(2)
	decision := map[string]string{"action": "uphold", "reason": reason}
	staff.staff(http.MethodPost, report+"/decision", decision, session, newID(t)).want(t, http.StatusOK)
	wantError(t, read(), 404, "NOT_FOUND")
	appeal := map[string]string{"explanation": "DEMO request for review"}
	f.api(http.MethodPost, report+"/appeal", appeal, chat.assignee.access, newID(t)).want(t, http.StatusCreated)
	allowed()
	checkAudit(3)

	f.exec(t, "UPDATE public.cases SET deletion_requested_at=clock_timestamp() WHERE id=$1", chat.item.ID)
	erased := read()
	checkPrivate(erased)
	wantError(t, erased, 404, "NOT_FOUND")
	checkAudit(3)
}
