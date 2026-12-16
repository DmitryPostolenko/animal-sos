package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestCaseMessagesIntegration(t *testing.T) {
	if os.Getenv("ASOS_CASE_MESSAGES") != "1" {
		t.Skip("requires the isolated Compose API, staff API, PostGIS and Mailpit services")
	}
	t.Run("durable retries and ordered polling", func(t *testing.T) {
		newCaseTestFixture(t, true).testMessageDelivery(t)
	})
	t.Run("per-sender rate limit preserves committed retries", func(t *testing.T) {
		newCaseTestFixture(t, true).testMessageRateLimit(t)
	})
	t.Run("current participant grants", func(t *testing.T) {
		newCaseTestFixture(t, true).testMessageGrants(t)
	})
	t.Run("configured send waits on the existing Case lock", func(t *testing.T) {
		newCaseTestFixture(t, true).testConfiguredMessageCaseLock(t)
	})
	t.Run("scoped audited staff reads", func(t *testing.T) {
		f := newCaseTestFixture(t, true)
		staff := staffAuthFixture{fixture: f.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN")}
		if staff.origin == "" {
			t.Fatal("STAFF_ADMIN_ORIGIN is required")
		}
		responderTestFixture{caseTestFixture: f, admin: staff}.testStaffMessages(t)
	})
}

func (f caseTestFixture) testConfiguredMessageCaseLock(t *testing.T) {
	t.Helper()
	chat := f.assignedChat(t)
	before := chat.countMessageWrites(t)
	command := caseMessageCommand{chat.assignment, newID(t), "DEMO locked Case message"}
	key := newID(t)
	ctx, cancel := context.WithTimeout(f.ctx, 5*time.Second)
	defer cancel()
	gate, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback(f.ctx)
	if _, err := gate.Exec(ctx, "SELECT id FROM public.cases WHERE id=$1 FOR UPDATE", chat.item.ID); err != nil {
		t.Fatal(err)
	}
	result := make(chan response, 1)
	sender := chat
	sender.fixture.ctx = ctx
	go func() { result <- sender.post(command, sender.reporter, key) }()
	waitCaseLock := time.NewTicker(5 * time.Millisecond)
	defer waitCaseLock.Stop()
	holder := int32(gate.Conn().PgConn().PID())
	for {
		var blocked bool
		if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE $1::integer=ANY(pg_blocking_pids(pid)) AND wait_event_type='Lock'
			AND strpos(query,'FOR UPDATE OF c FOR SHARE OF r')>0
			AND strpos(query,'c.deletion_requested_at IS NULL')>0)`, holder).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case early := <-result:
			t.Fatalf("message finished before the original Case lock was witnessed: %d %v", early.status, early.err)
		case <-waitCaseLock.C:
		case <-ctx.Done():
			t.Fatal("the configured message route did not wait on the expected PostgreSQL Case lock")
		}
	}
	if err := gate.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	first := decode[caseMessageView](t, awaitSignalBarrier(t, ctx, result), http.StatusCreated)
	replayed := chat.send(t, command, chat.reporter, key)
	if first != replayed || chat.countMessageWrites(t) != (messageWriteCounts{before.messages + 1, before.events + 1, before.jobs + 1, before.receipts + 1}) {
		t.Fatal("waiting send and replay did not preserve the single original write unit")
	}
	t.Log("configured message route waited on the exact Case lock and committed one message, event, outbox job and receipt")
}

type caseMessageCommand struct {
	AssignmentID string `json:"assignment_id"`
	ClientID     string `json:"client_message_id"`
	Text         string `json:"plain_text"`
}

type caseMessageView struct {
	ID           string    `json:"id"`
	SenderID     string    `json:"sender_id"`
	AssignmentID string    `json:"assignment_id"`
	Text         string    `json:"plain_text"`
	SentAt       time.Time `json:"sent_at"`
}

type caseMessagePage struct {
	Items []caseMessageView `json:"items"`
	Next  *string           `json:"next_cursor"`
	After string            `json:"after_cursor"`
}

type caseMessageFixture struct {
	caseTestFixture
	item        publishedCase
	publication casePublication
	reporter    responderActor
	assignee    responderActor
	assignment  string
	path        string
}

func (f caseTestFixture) assignedChat(t *testing.T) caseMessageFixture {
	t.Helper()
	reporterID, access := f.reporter(t)
	body := f.publication(t)
	item := f.assertPublished(t, f.createCase(body, access, newID(t)), reporterID, body)
	assignee := f.newAssignmentResponder(t, body.Location)
	path := "/cases/" + item.ID
	assignment := assertPrivateAssignmentResponse(t, f.assignmentCommand(path+"/claim", nil, assignee.access, newID(t), 1),
		item, assignee.id, 2)
	return caseMessageFixture{caseTestFixture: f, item: item, publication: body,
		reporter: responderActor{id: reporterID, access: access}, assignee: assignee,
		assignment: assignment, path: path}
}

func (f caseMessageFixture) post(command caseMessageCommand, actor responderActor, key string) response {
	return f.api(http.MethodPost, f.path+"/messages", command, actor.access, key)
}

func (f caseMessageFixture) list(actor responderActor, query string) response {
	return f.api(http.MethodGet, f.path+"/messages"+query, nil, actor.access, "")
}

func (f caseMessageFixture) send(t *testing.T, command caseMessageCommand, actor responderActor, key string) caseMessageView {
	t.Helper()
	reply := f.post(command, actor, key)
	assertCaseNoStore(t, reply)
	assertMessageFields(t, decode[caseObject](t, reply, http.StatusCreated))
	item := decode[caseMessageView](t, reply, http.StatusCreated)
	if item.ID == "" || item.SenderID != actor.id || item.AssignmentID != command.AssignmentID ||
		item.Text != command.Text || item.SentAt.IsZero() {
		t.Fatal("send did not return the committed message projection")
	}
	return item
}

func assertMessageFields(t *testing.T, fields caseObject) {
	t.Helper()
	assertCaseFields(t, fields, "id", "sender_id", "assignment_id", "plain_text", "sent_at")
}

func assertMessagePage(t *testing.T, reply response, wantIDs ...string) caseMessagePage {
	t.Helper()
	assertCaseNoStore(t, reply)
	fields := decode[caseObject](t, reply, http.StatusOK)
	assertCaseFields(t, fields, "items", "next_cursor", "after_cursor")
	var items []caseObject
	if err := json.Unmarshal(fields["items"], &items); err != nil || items == nil {
		t.Fatal("message page is missing its items array")
	}
	page := decode[caseMessagePage](t, reply, http.StatusOK)
	if page.After == "" || len(items) != len(wantIDs) {
		t.Fatalf("wanted a polling watermark and %d messages, received %d messages", len(wantIDs), len(items))
	}
	for i, field := range items {
		assertMessageFields(t, field)
		item := page.Items[i]
		if item.ID != wantIDs[i] || item.SenderID == "" || item.AssignmentID == "" || item.Text == "" || item.SentAt.IsZero() {
			t.Fatal("message page returned an invalid item or message order")
		}
	}
	return page
}

type messageWriteCounts struct {
	messages int
	events   int
	jobs     int
	receipts int
}

func (f caseMessageFixture) countMessageWrites(t *testing.T) messageWriteCounts {
	t.Helper()
	var got messageWriteCounts
	if err := f.db.QueryRow(f.ctx, `
		SELECT (SELECT count(*) FROM public.case_messages WHERE case_id = $1),
		       (SELECT count(*) FROM public.case_events WHERE case_id = $1),
		       (SELECT count(*) FROM public.outbox_jobs o JOIN public.case_events e ON e.id = o.event_id WHERE e.case_id = $1),
		       (SELECT count(*) FROM public.idempotency_records WHERE case_id = $1 AND operation = 'case.message')`, f.item.ID).
		Scan(&got.messages, &got.events, &got.jobs, &got.receipts); err != nil {
		t.Fatal("could not count message transaction artifacts")
	}
	return got
}

func (f caseTestFixture) testMessageDelivery(t *testing.T) {
	chat := f.assignedChat(t)
	firstPoll := assertMessagePage(t, chat.list(chat.reporter, ""))
	if firstPoll.Next != nil {
		t.Fatal("empty history returned a continuation")
	}
	command := caseMessageCommand{chat.assignment, newID(t), "DEMO reporter chat message"}
	key := newID(t)
	before := chat.countMessageWrites(t)
	t.Run("message, event and receipt roll back when the outbox fails", func(t *testing.T) {
		f.caseDDL(t, `
			CREATE FUNCTION public.demo_fail_message_outbox() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				RAISE EXCEPTION 'DEMO message outbox failure';
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_message_outbox()") })
		f.caseDDL(t, `
			CREATE TRIGGER demo_fail_message_outbox BEFORE INSERT ON public.outbox_jobs
			FOR EACH ROW WHEN (NEW.kind = 'case_message')
			EXECUTE FUNCTION public.demo_fail_message_outbox()`)
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_message_outbox ON public.outbox_jobs") })

		wantError(t, chat.post(command, chat.reporter, key), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if got := chat.countMessageWrites(t); got != before {
			t.Fatal("failed message send left a committed message, event, outbox job or receipt")
		}
		assertMessagePage(t, chat.list(chat.reporter, ""))
	})

	// Discard the first successful response before decoding a message ID.
	chat.post(command, chat.reporter, key).want(t, http.StatusCreated)
	var committedID string
	if err := f.db.QueryRow(f.ctx, `
		SELECT id FROM public.case_messages WHERE case_id = $1 AND sender_id = $2 AND client_message_id = $3`,
		chat.item.ID, chat.reporter.id, command.ClientID).Scan(&committedID); err != nil {
		t.Fatal("could not find the first commit after discarding the response")
	}
	first := chat.send(t, command, chat.reporter, key)
	if first.ID != committedID {
		t.Fatal("HTTP replay changed the committed message ID")
	}
	if got := chat.countMessageWrites(t); got != (messageWriteCounts{1, before.events + 1, before.jobs + 1, 1}) {
		t.Fatal("send and replay did not commit exactly one message, event, outbox job and receipt")
	}
	var outboxSafe bool
	if err := f.db.QueryRow(f.ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM public.case_messages m
		    JOIN public.case_events e ON e.id = m.event_id AND e.case_id = m.case_id
		    JOIN public.outbox_jobs j ON j.event_id = e.id AND j.kind = 'case_message'
		    WHERE m.id = $1 AND e.safe_payload->>'message_id' = m.id::text
		      AND strpos(e.safe_payload::text, m.plain_text) = 0
		      AND strpos(to_jsonb(j)::text, m.plain_text) = 0
		)`, first.ID).Scan(&outboxSafe); err != nil || !outboxSafe {
		t.Fatal("message outbox did not contain a safe message reference")
	}

	changed := command
	changed.Text = "DEMO changed chat text"
	wantError(t, chat.post(changed, chat.reporter, key), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	wantError(t, chat.post(changed, chat.reporter, newID(t)), http.StatusConflict, "CLIENT_MESSAGE_ID_REUSED")
	f.exec(t, `UPDATE public.idempotency_records SET expires_at = statement_timestamp() - interval '1 second'
		WHERE case_id = $1 AND operation = 'case.message'`, chat.item.ID)
	wantError(t, chat.post(changed, chat.reporter, key), http.StatusConflict, "CLIENT_MESSAGE_ID_REUSED")
	for _, retryKey := range []string{key, newID(t)} {
		if got := chat.send(t, command, chat.reporter, retryKey); got != first {
			t.Fatal("the durable client message ID did not recover the original message")
		}
	}
	if got := chat.countMessageWrites(t); got.messages != 1 || got.events != before.events+1 || got.jobs != before.jobs+1 {
		t.Fatal("durable retry created duplicate delivery effects")
	}

	// The same HTTP key and client ID are independent for a different sender.
	second := chat.send(t, caseMessageCommand{chat.assignment, command.ClientID, "DEMO responder chat message"}, chat.assignee, key)
	both := []string{first.ID, second.ID}
	slices.Sort(both)
	f.exec(t, "UPDATE public.case_messages SET sent_at = statement_timestamp() WHERE case_id = $1", chat.item.ID)

	poll := func(after string) response {
		t.Helper()
		return chat.list(chat.reporter, "?limit=1&after_cursor="+url.QueryEscape(after))
	}
	page := assertMessagePage(t, poll(firstPoll.After), both[0])
	if page.Next == nil {
		t.Fatal("limited polling did not indicate that another message was available")
	}
	page = assertMessagePage(t, poll(page.After), both[1])
	if page.Next != nil {
		t.Fatal("polling reported another page after consuming both messages")
	}
	empty := assertMessagePage(t, poll(page.After))

	history := assertMessagePage(t, chat.list(chat.reporter, "?limit=1"), both[1])
	if history.Next == nil {
		t.Fatal("history was missing a continuation for the older message")
	}
	historyQuery := "?limit=1&cursor=" + url.QueryEscape(*history.Next)
	oldest := assertMessagePage(t, chat.list(chat.reporter, historyQuery), both[0])
	if oldest.Next != nil || !oldest.Items[0].SentAt.Equal(history.Items[0].SentAt) {
		t.Fatal("history did not traverse both messages at the same timestamp")
	}
	for _, query := range []string{
		historyQuery + "&after_cursor=" + url.QueryEscape(page.After),
		"?after_cursor=" + url.QueryEscape(*history.Next),
		"?cursor=" + url.QueryEscape(page.After),
	} {
		wantError(t, chat.list(chat.reporter, query), http.StatusBadRequest, "VALIDATION_FAILED")
	}
	wantError(t, chat.list(chat.assignee, "?after_cursor="+url.QueryEscape(page.After)), http.StatusBadRequest, "VALIDATION_FAILED")
	third := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO next chat message"}, chat.assignee, newID(t))
	assertMessagePage(t, poll(empty.After), third.ID)

	otherBody := f.publication(t)
	other := f.assertPublished(t, f.createCase(otherBody, chat.reporter.access, newID(t)), chat.reporter.id, otherBody)
	otherPath := "/cases/" + other.ID
	otherAssignment := assertPrivateAssignmentResponse(t,
		f.assignmentCommand(otherPath+"/claim", nil, chat.assignee.access, newID(t), 1), other, chat.assignee.id, 2)
	wantError(t, f.api(http.MethodGet, otherPath+"/messages?after_cursor="+url.QueryEscape(page.After), nil, chat.reporter.access, ""),
		http.StatusBadRequest, "VALIDATION_FAILED")
	wantError(t, f.api(http.MethodPost, otherPath+"/messages", caseMessageCommand{otherAssignment, newID(t), command.Text}, chat.reporter.access, key),
		http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
}

func (f caseTestFixture) testMessageRateLimit(t *testing.T) {
	chat := f.assignedChat(t)
	const limit = 30
	command := caseMessageCommand{chat.assignment, newID(t), "DEMO chat rate limit fixture"}
	key := newID(t)
	first := chat.send(t, command, chat.reporter, key)
	if retry := chat.send(t, command, chat.reporter, key); retry != first {
		t.Fatal("retry changed the committed message before reaching the send limit")
	}
	for i := 1; i < limit; i++ {
		chat.send(t, caseMessageCommand{chat.assignment, newID(t), command.Text}, chat.reporter, newID(t))
	}
	before := chat.countMessageWrites(t)
	limited := chat.post(caseMessageCommand{chat.assignment, newID(t), command.Text}, chat.reporter, newID(t))
	wantError(t, limited, http.StatusTooManyRequests, "RATE_LIMITED")
	wait, err := strconv.Atoi(limited.header.Get("Retry-After"))
	if err != nil || wait < 1 || wait > 60 {
		t.Fatal("rate-limited send did not return a valid retry delay")
	}
	if retry := chat.send(t, command, chat.reporter, key); retry != first {
		t.Fatal("sender limit suppressed the committed message receipt")
	}
	if got := chat.countMessageWrites(t); got != before || got.messages != limit {
		t.Fatal("rate limit rejection or retry committed another delivery")
	}
	chat.send(t, caseMessageCommand{chat.assignment, newID(t), command.Text}, chat.assignee, newID(t))
}

func (f caseTestFixture) testMessageGrants(t *testing.T) {
	chat := f.assignedChat(t)
	newAssignee := f.newAssignmentResponder(t, chat.publication.Location)
	outsiderID, outsiderAccess := f.reporter(t)
	outsider := responderActor{id: outsiderID, access: outsiderAccess}

	firstCommand := caseMessageCommand{chat.assignment, newID(t), "DEMO first assignment reporter message"}
	firstKey := newID(t)
	first := chat.send(t, firstCommand, chat.reporter, firstKey)
	assigneeCommand := caseMessageCommand{chat.assignment, newID(t), "DEMO first assignment responder message"}
	assigneeKey := newID(t)
	second := chat.send(t, assigneeCommand, chat.assignee, assigneeKey)
	reporterPage := assertMessagePage(t, chat.list(chat.reporter, ""), second.ID, first.ID)
	assigneePage := assertMessagePage(t, chat.list(chat.assignee, ""), second.ID, first.ID)

	for _, actor := range []responderActor{outsider, newAssignee} {
		wantError(t, chat.list(actor, ""), http.StatusNotFound, "NOT_FOUND")
		wantError(t, chat.post(firstCommand, actor, firstKey), http.StatusNotFound, "NOT_FOUND")
	}
	wantError(t, chat.list(responderActor{}, ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, chat.post(firstCommand, responderActor{}, firstKey), http.StatusUnauthorized, "AUTH_REQUIRED")
	for _, access := range []string{outsider.access, ""} {
		reply := f.api(http.MethodGet, chat.path+"/events", nil, access, "")
		reply.want(t, http.StatusOK)
		if bytes.Contains(reply.body, []byte(firstCommand.Text)) || bytes.Contains(reply.body, []byte(assigneeCommand.Text)) {
			t.Fatal("case history exposed private message text")
		}
	}

	assertSafeAssignmentResponse(t, f.assignmentCommand(chat.path+"/release", map[string]string{"reason": "DEMO shift change"},
		chat.assignee.access, newID(t), 2), chat.item, "open")
	wantError(t, chat.list(chat.assignee, "?after_cursor="+url.QueryEscape(assigneePage.After)), http.StatusNotFound, "NOT_FOUND")
	wantError(t, chat.post(assigneeCommand, chat.assignee, assigneeKey), http.StatusNotFound, "NOT_FOUND")
	wantError(t, chat.post(firstCommand, chat.reporter, firstKey), http.StatusConflict, "CASE_ASSIGNMENT_CHANGED")
	assertMessagePage(t, chat.list(chat.reporter, ""), second.ID, first.ID)

	assignment := assertPrivateAssignmentResponse(t,
		f.assignmentCommand(chat.path+"/claim", nil, newAssignee.access, newID(t), 3), chat.item, newAssignee.id, 4)
	wantError(t, chat.list(chat.reporter, "?after_cursor="+url.QueryEscape(reporterPage.After)), http.StatusBadRequest, "VALIDATION_FAILED")
	wantError(t, chat.list(newAssignee, "?after_cursor="+url.QueryEscape(assigneePage.After)), http.StatusBadRequest, "VALIDATION_FAILED")
	assertMessagePage(t, chat.list(newAssignee, ""))
	wantError(t, chat.post(firstCommand, chat.reporter, firstKey), http.StatusConflict, "CASE_ASSIGNMENT_CHANGED")
	changed := firstCommand
	changed.AssignmentID = assignment
	wantError(t, chat.post(changed, chat.reporter, firstKey), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	wantError(t, chat.post(changed, chat.reporter, newID(t)), http.StatusConflict, "CLIENT_MESSAGE_ID_REUSED")

	newCommand := caseMessageCommand{assignment, newID(t), "DEMO current assignment reporter message"}
	newKey := newID(t)
	third := chat.send(t, newCommand, chat.reporter, newKey)
	currentCommand := caseMessageCommand{assignment, newID(t), "DEMO current assignment responder message"}
	currentKey := newID(t)
	fourth := chat.send(t, currentCommand, newAssignee, currentKey)
	currentPage := assertMessagePage(t, chat.list(newAssignee, ""), fourth.ID, third.ID)
	assertMessagePage(t, chat.list(chat.reporter, ""), fourth.ID, third.ID, second.ID, first.ID)

	t.Run("blocks hide affected messages in either direction", func(t *testing.T) {
		// Seed the policy directly while the assignment still exists to exercise
		// chat's own block check independently of the future block command.
		for _, pair := range [][2]string{{chat.reporter.id, newAssignee.id}, {newAssignee.id, chat.reporter.id}} {
			f.exec(t, "INSERT INTO public.user_blocks (blocker_id, blocked_user_id) VALUES ($1, $2)", pair[0], pair[1])
			t.Run("blocked pair", func(t *testing.T) {
				t.Cleanup(func() {
					f.exec(t, "DELETE FROM public.user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2", pair[0], pair[1])
				})
				wantError(t, chat.list(newAssignee, "?after_cursor="+url.QueryEscape(currentPage.After)), http.StatusNotFound, "NOT_FOUND")
				wantError(t, chat.post(currentCommand, newAssignee, currentKey), http.StatusNotFound, "NOT_FOUND")
				wantError(t, chat.post(newCommand, chat.reporter, newKey), http.StatusConflict, "CASE_ASSIGNMENT_CHANGED")
				assertMessagePage(t, chat.list(chat.reporter, ""), second.ID, first.ID)
			})
		}
	})

	outcome := map[string]string{"outcome": "handed_over", "outcome_note": "DEMO handed over to a clinic"}
	assertLifecycleSummary(t, f.assignmentCommand(chat.path+"/complete", outcome, newAssignee.access, newID(t), 4),
		chat.item.ID, "completed", "handed_over", "")
	wantError(t, chat.list(newAssignee, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, chat.post(currentCommand, newAssignee, currentKey), http.StatusNotFound, "NOT_FOUND")
	wantError(t, chat.post(newCommand, chat.reporter, newKey), http.StatusConflict, "CASE_ASSIGNMENT_CHANGED")
	assertMessagePage(t, chat.list(chat.reporter, ""), fourth.ID, third.ID, second.ID, first.ID)
	f.exec(t, "UPDATE public.cases SET closed_at = statement_timestamp() - interval '90 days' WHERE id = $1", chat.item.ID)
	wantError(t, chat.list(chat.reporter, ""), http.StatusNotFound, "NOT_FOUND")
}

func (f responderTestFixture) testStaffMessages(t *testing.T) {
	chat := f.assignedChat(t)
	first := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO staff fixture reporter message"}, chat.reporter, newID(t))
	second := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO staff fixture responder message"}, chat.assignee, newID(t))
	email, staffID := f.admin.staffAccount(t)
	grant := f.grantResponderReviewer(t, staffID)
	staff, _, _ := f.admin.enrollStaff(t, email, staffID)
	path := chat.path + "/messages/access"
	const reason = "DEMO review coordination handoff"
	read := func(credentials staffCredentials, purpose, after string) response {
		t.Helper()
		body := map[string]any{"reason": purpose, "limit": 1}
		if after != "" {
			body["after_cursor"] = after
		}
		return f.admin.staff(http.MethodPost, path, body, credentials, "")
	}
	assertAudits := func(want int) {
		t.Helper()
		var count, valid, distinctRequests int
		if err := f.db.QueryRow(f.ctx, `
			SELECT count(*), count(*) FILTER (WHERE target_type = 'case' AND region_id = $3 AND reason = $4
				AND created_at <= statement_timestamp() AND strpos(to_jsonb(a)::text, $5) = 0 AND strpos(to_jsonb(a)::text, $6) = 0),
			       count(DISTINCT request_id)
			FROM public.staff_audit_events a
			WHERE actor_id = $1 AND target_id = $2 AND action = 'read_private'`,
			staffID, chat.item.ID, f.regionID, reason, first.Text, second.Text).Scan(&count, &valid, &distinctRequests); err != nil ||
			count != want || valid != want || distinctRequests != want {
			t.Fatal("staff read audit did not record each page with its actor, target, region, reason and request ID")
		}
	}

	wantError(t, read(staffCredentials{}, reason, ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, read(staffCredentials{cookie: staff.cookie}, reason, ""), http.StatusForbidden, "CSRF_INVALID")
	wrongOrigin := f.admin
	wrongOrigin.origin = "https://demo-wrong-origin.invalid"
	wantError(t, wrongOrigin.staff(http.MethodPost, path, map[string]string{"reason": reason}, staff, ""),
		http.StatusForbidden, "CSRF_INVALID")
	wantError(t, read(staff, "  ", ""), http.StatusBadRequest, "VALIDATION_FAILED")
	assertAudits(0)

	page := assertMessagePage(t, read(staff, reason, ""), first.ID)
	assertAudits(1)
	wantError(t, read(staff, "DEMO another purpose", page.After), http.StatusBadRequest, "VALIDATION_FAILED")
	assertAudits(1)
	assertMessagePage(t, read(staff, reason, page.After), second.ID)
	assertAudits(2)
	t.Run("private text is withheld when audit insertion fails", func(t *testing.T) {
		f.caseDDL(t, `
			CREATE FUNCTION public.demo_fail_message_audit() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				RAISE EXCEPTION 'DEMO message audit failure';
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_message_audit()") })
		f.caseDDL(t, `
			CREATE TRIGGER demo_fail_message_audit BEFORE INSERT ON public.staff_audit_events
			FOR EACH ROW WHEN (NEW.action = 'read_private')
			EXECUTE FUNCTION public.demo_fail_message_audit()`)
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_message_audit ON public.staff_audit_events") })

		reply := read(staff, reason, page.After)
		wantError(t, reply, http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if bytes.Contains(reply.body, []byte(second.Text)) {
			t.Fatal("failed audit exposed private message text")
		}
		assertAudits(2)
	})

	// Keep the full staff session valid with a grant in a different region.
	otherRegion := f.admin.staffRegion(t)
	f.exec(t, "INSERT INTO public.staff_grants (account_id, role, region_id) VALUES ($1, 'moderator', $2)", staffID, otherRegion)
	f.exec(t, "UPDATE public.staff_grants SET revoked_at = statement_timestamp() WHERE id = $1", grant)
	wantError(t, read(staff, reason, page.After), http.StatusNotFound, "NOT_FOUND")
	assertAudits(2)
}
