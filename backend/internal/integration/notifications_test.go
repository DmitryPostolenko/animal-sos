package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/jackc/pgx/v5"
)

func TestNotificationIntegration(t *testing.T) {
	if os.Getenv("ASOS_NOTIFICATIONS") != "1" {
		t.Skip("requires the isolated Compose API, PostGIS and Mailpit with delivery driven by the test")
	}
	for _, tc := range []struct {
		name string
		run  func(caseTestFixture, *testing.T)
	}{
		{"recipient pages and stable read acknowledgements", caseTestFixture.testNotificationInbox},
		{"blocks invalidate leased messages and remove old inbox references", caseTestFixture.testBlockedNotification},
		{"delayed chat cannot reach a former or replacement assignee", caseTestFixture.testStaleNotificationGrant},
		{"dispatch generation fences old work", caseTestFixture.testStaleNotificationDispatch},
		{"stale eligibility link returns only the current allowed status", caseTestFixture.testStaleEligibilityStatus},
		{"blocked delivery leaves waiting work available", caseTestFixture.testSerialNoticeClaims},
		{"lease contention, expiry, and committed delivery replay", caseTestFixture.testNotificationLeaseRecovery},
		{"fenced delivery waits on the case before locking the job", caseTestFixture.testFencedCaseJobLockOrder},
		{"missing or mismatched event preserves the current leases", caseTestFixture.testFencedCaseJobEventMiss},
		{"exhausted claim slot does not consume the next due job", caseTestFixture.testExhaustedNoticeClaim},
		{"expiry after inbox insert rolls back acknowledgement", caseTestFixture.testNotificationLateLeaseExpiry},
		{"worker retry only changes a current unexpired lease", caseTestFixture.testNotificationRetryFence},
		{"delivery rollback, retry and exhaustion", caseTestFixture.testNotificationRetry},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.run(newCaseTestFixture(t, true), t)
		})
	}
}

func TestNotificationWorkerCompose(t *testing.T) {
	if os.Getenv("ASOS_NOTIFICATIONS_WORKER") != "1" {
		t.Skip("requires the isolated Compose stack with notification delivery enabled")
	}
	t.Run("staff queue uses worker settings", testStaffQueueWindows)
	for _, urgency := range []string{"urgent", "standard"} {
		t.Run(urgency, func(t *testing.T) { testConfiguredDispatch(t, urgency) })
	}
}

func testConfiguredDispatch(t *testing.T, urgency string) {
	f := newCaseTestFixture(t, true)
	reporter, access := f.reporter(t)
	body := f.publication(t)
	body.Urgency = urgency
	recipient := f.newAssignmentResponder(t, body.Location)
	item := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	job := f.dispatchNotice(t, item.ID, "created", 1)

	timeout := time.NewTimer(20 * time.Second)
	defer timeout.Stop()
	poll := time.NewTicker(150 * time.Millisecond)
	defer poll.Stop()
	for {
		reply := f.inbox(recipient.access, "")
		page := decode[inboxPage](t, reply, http.StatusOK)
		if len(page.Items) != 0 {
			id := f.noticeID(t, job, recipient.id)
			entry := assertInbox(t, reply, id).Items[0]
			assertInboxCase(t, entry, "eligible_case_opened", item.ID)
			f.assertNoticeJob(t, job, "done", 1, 1)
			_, at, due := f.responseDeadline(t, item.ID, 1)
			if due.Sub(at) != configuredWindow(t, urgency) {
				t.Fatalf("unexpected %s response window %v", urgency, due.Sub(at))
			}
			f.awaitConfiguredModerationProjection(t, recipient.id)
			return
		}
		select {
		case <-timeout.C:
			t.Fatal("running Compose worker did not deliver the eligible case notification")
		case <-poll.C:
		}
	}
}

type inboxItem struct {
	ID        string     `json:"id"`
	Type      string     `json:"type"`
	CaseID    *string    `json:"case_id"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at"`
}

type inboxPage struct {
	Items []inboxItem `json:"items"`
	Next  *string     `json:"next_cursor"`
}

func (f caseTestFixture) inbox(access, query string) response {
	return f.api(http.MethodGet, "/notifications"+query, nil, access, "")
}

func assertInbox(t *testing.T, reply response, wantIDs ...string) inboxPage {
	t.Helper()
	assertCaseNoStore(t, reply)
	fields := decode[caseObject](t, reply, http.StatusOK)
	assertCaseFields(t, fields, "items", "next_cursor")
	var items []caseObject
	if err := json.Unmarshal(fields["items"], &items); err != nil || items == nil {
		t.Fatal("inbox page did not return an items array")
	}
	if len(items) != len(wantIDs) {
		t.Fatalf("wanted %d inbox entries, received %d", len(wantIDs), len(items))
	}
	page := decode[inboxPage](t, reply, http.StatusOK)
	for i, fields := range items {
		assertCaseFields(t, fields, "id", "type", "case_id", "report_id", "created_at", "read_at", "report_reply_key")
		if item := page.Items[i]; item.ID != wantIDs[i] || item.Type == "" || item.CreatedAt.IsZero() {
			t.Fatal("inbox returned invalid metadata or an unexpected entry order")
		}
		if string(fields["report_id"]) != "null" || string(fields["report_reply_key"]) != "null" {
			t.Fatal("case notification unexpectedly returned report metadata")
		}
	}
	return page
}

func assertInboxCase(t *testing.T, item inboxItem, typ, caseID string) {
	t.Helper()
	if item.Type != typ || (caseID == "" && item.CaseID != nil) ||
		(caseID != "" && (item.CaseID == nil || *item.CaseID != caseID)) {
		t.Fatal("inbox returned the wrong notification type or current case reference")
	}
}

func (f caseTestFixture) testNotificationInbox(t *testing.T) {
	chat := f.assignedChat(t)
	_, outsider := f.reporter(t)
	newNotice := func() string {
		job := chat.queueMessageNotice(t, chat.reporter)
		f.deliverNotice(t, job)
		return f.noticeID(t, job, chat.assignee.id)
	}
	ids := []string{newNotice(), newNotice()}
	slices.Sort(ids)
	f.exec(t, `UPDATE public.in_app_notifications SET created_at = statement_timestamp() - interval '1 day'
		WHERE id IN ($1, $2)`, ids[0], ids[1])
	first := assertInbox(t, f.inbox(chat.assignee.access, "?limit=1"), ids[1])
	assertInboxCase(t, first.Items[0], "case_message_received", chat.item.ID)
	if first.Next == nil || *first.Next == "" || first.Items[0].ReadAt != nil {
		t.Fatal("first inbox page lost the continuation or marked delivery as read")
	}
	cursor := url.QueryEscape(*first.Next)
	newestID := newNotice()
	second := assertInbox(t, f.inbox(chat.assignee.access, "?limit=1&cursor="+cursor), ids[0])
	assertInboxCase(t, second.Items[0], "case_message_received", chat.item.ID)
	if second.Next != nil || !second.Items[0].CreatedAt.Equal(first.Items[0].CreatedAt) {
		t.Fatal("equal-time entries did not paginate by ID after a newer delivery")
	}
	assertInbox(t, f.inbox(chat.assignee.access, ""), newestID, ids[1], ids[0])
	assertInbox(t, f.inbox(chat.reporter.access, ""))
	assertInbox(t, f.inbox(outsider, ""))
	wantError(t, f.inbox("", ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, f.inbox(outsider, "?cursor="+cursor), http.StatusBadRequest, "VALIDATION_FAILED")
	for _, query := range []string{"?cursor=%21invalid", "?scope=all", "?limit=0", "?limit=101"} {
		wantError(t, f.inbox(chat.assignee.access, query), http.StatusBadRequest, "VALIDATION_FAILED")
	}

	readPath := "/notifications/" + ids[1] + "/read"
	wantError(t, f.api(http.MethodPost, readPath, nil, outsider, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.api(http.MethodPost, "/notifications/"+newID(t)+"/read", nil, chat.assignee.access, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.api(http.MethodPost, readPath, nil, "", ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	var initialRead time.Time
	for i := range 2 {
		reply := f.api(http.MethodPost, readPath, nil, chat.assignee.access, "")
		reply.want(t, http.StatusNoContent)
		assertCaseNoStore(t, reply)
		if len(reply.body) != 0 {
			t.Fatal("notification acknowledgement returned a response body")
		}
		page := assertInbox(t, f.inbox(chat.assignee.access, ""), newestID, ids[1], ids[0])
		if page.Items[0].ReadAt != nil || page.Items[1].ReadAt == nil || page.Items[2].ReadAt != nil {
			t.Fatal("notification acknowledgement did not update exactly one entry")
		}
		at := *page.Items[1].ReadAt
		if at.IsZero() || (i != 0 && !at.Equal(initialRead)) {
			t.Fatal("repeated acknowledgement changed the first read timestamp")
		}
		initialRead = at
	}

	replyJob := chat.queueMessageNotice(t, chat.assignee)
	f.deliverNotice(t, replyJob)
	f.assertNoticeJob(t, replyJob, "done", 1, 1)
	replyID := f.noticeID(t, replyJob, chat.reporter.id)
	reporter := assertInbox(t, f.inbox(chat.reporter.access, ""), replyID)
	assertInboxCase(t, reporter.Items[0], "case_message_received", chat.item.ID)
}

func (f caseTestFixture) testBlockedNotification(t *testing.T) {
	chat := f.assignedChat(t)
	job := chat.queueMessageNotice(t, chat.reporter)
	f.deliverNotice(t, job)
	oldID := f.noticeID(t, job, chat.assignee.id)
	before := assertInbox(t, f.inbox(chat.assignee.access, ""), oldID)
	assertInboxCase(t, before.Items[0], "case_message_received", chat.item.ID)

	delayed := chat.queueMessageNotice(t, chat.reporter)
	lease := f.claimNotice(t, delayed)
	assertBlockResult(t, f.block(chat.reporter, chat.assignee.id, newID(t)), "open", chat.item.ID)
	f.processNotice(t, lease)
	f.assertNoticeJob(t, delayed, "superseded", 1, 0)
	after := assertInbox(t, f.inbox(chat.assignee.access, ""), oldID)
	assertInboxCase(t, after.Items[0], "case_message_received", "")

	replacement := f.newAssignmentResponder(t, chat.publication.Location)
	chat.assignment = assertPrivateAssignmentResponse(t,
		f.assignmentCommand(chat.path+"/claim", nil, replacement.access, newID(t), 3), chat.item, replacement.id, 4)
	assertInbox(t, f.inbox(replacement.access, ""))
	current := chat.queueMessageNotice(t, chat.reporter)
	f.deliverNotice(t, current)
	currentID := f.noticeID(t, current, replacement.id)
	page := assertInbox(t, f.inbox(replacement.access, ""), currentID)
	assertInboxCase(t, page.Items[0], "case_message_received", chat.item.ID)
	retained := assertInbox(t, f.inbox(chat.assignee.access, ""), oldID)
	assertInboxCase(t, retained.Items[0], "case_message_received", "")
}

func (f caseTestFixture) testStaleNotificationGrant(t *testing.T) {
	chat := f.assignedChat(t)
	delayed := chat.queueMessageNotice(t, chat.reporter)
	assertSafeAssignmentResponse(t, f.assignmentCommand(chat.path+"/release", map[string]string{"reason": "DEMO shift ended"},
		chat.assignee.access, newID(t), 2), chat.item, "open")
	replacement := f.newAssignmentResponder(t, chat.publication.Location)
	assertPrivateAssignmentResponse(t,
		f.assignmentCommand(chat.path+"/claim", nil, replacement.access, newID(t), 3), chat.item, replacement.id, 4)
	f.deliverNotice(t, delayed)
	f.assertNoticeJob(t, delayed, "superseded", 1, 0)
	assertInbox(t, f.inbox(chat.assignee.access, ""))
	assertInbox(t, f.inbox(replacement.access, ""))
}

func (f caseTestFixture) testStaleNotificationDispatch(t *testing.T) {
	reporter, access := f.reporter(t)
	body := f.publication(t)
	responder := f.newAssignmentResponder(t, body.Location)
	item := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	oldJob := f.dispatchNotice(t, item.ID, "created", 1)
	lease := f.claimNotice(t, oldJob)

	point := body.Location
	point.Lat += 0.001
	f.patchCase("/cases/"+item.ID, map[string]any{"location": point}, access, newID(t), `"1"`).want(t, http.StatusOK)
	currentJob := f.dispatchNotice(t, item.ID, "location_updated", 2)
	f.processNotice(t, lease)
	f.assertNoticeJob(t, oldJob, "superseded", 1, 0)
	assertInbox(t, f.inbox(responder.access, ""))

	f.deliverNotice(t, currentJob)
	f.assertNoticeJob(t, currentJob, "done", 1, 1)
	id := f.noticeID(t, currentJob, responder.id)
	page := assertInbox(t, f.inbox(responder.access, ""), id)
	assertInboxCase(t, page.Items[0], "eligible_case_opened", item.ID)
	f.exec(t, "UPDATE public.service_regions SET enabled = false WHERE id = $1", f.regionID)
	after := assertInbox(t, f.inbox(responder.access, ""), id)
	assertInboxCase(t, after.Items[0], page.Items[0].Type, "")
}

func (f caseTestFixture) testStaleEligibilityStatus(t *testing.T) {
	reporter, owner := f.reporter(t)
	body := f.publication(t)
	recipient := f.newAssignmentResponder(t, body.Location)
	winner := f.newAssignmentResponder(t, body.Location)
	item := f.assertPublished(t, f.createCase(body, owner, newID(t)), reporter, body)
	job := f.dispatchNotice(t, item.ID, "created", 1)
	f.deliverNotice(t, job)
	id := f.noticeID(t, job, recipient.id)
	noticePath := "/notifications/" + id
	casePath := "/cases/" + item.ID
	resolve := func(access string) response {
		headers := http.Header{}
		headers.Set("Authorization", "Bearer "+access)
		headers.Set("X-Animal-SOS-Include-Case-Status", "true")
		return f.request(http.MethodGet, apiURL+noticePath, nil, headers)
	}
	assertStatus := func(status string) {
		t.Helper()
		reply := resolve(recipient.access)
		assertCaseNoStore(t, reply)
		fields := decode[caseObject](t, reply, http.StatusOK)
		assertCaseFields(t, fields, "id", "type", "case_id", "report_id", "created_at", "read_at", "report_reply_key", "eligibility_case_status")
		if caseString(fields, "id") != id || caseString(fields, "eligibility_case_status") != status ||
			string(fields["case_id"]) != "null" || string(fields["read_at"]) != "null" {
			t.Fatal("late notification disclosed a case reference, marked read or returned the wrong status")
		}
	}
	current := decode[caseObject](t, resolve(recipient.access), http.StatusOK)
	assertCaseFields(t, current, "id", "type", "case_id", "report_id", "created_at", "read_at", "report_reply_key")
	if caseString(current, "case_id") != item.ID {
		t.Fatal("current eligible notification lost its case link")
	}
	assertPrivateAssignmentResponse(t, f.assignmentCommand(casePath+"/claim", nil, winner.access, newID(t), 1), item, winner.id, 2)
	assertStatus("accepted")
	wantError(t, resolve(winner.access), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.api(http.MethodGet, noticePath, nil, recipient.access, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.assignmentCommand(casePath+"/claim", nil, recipient.access, newID(t), 2), http.StatusConflict, "CASE_ALREADY_ASSIGNED")

	f.assignmentCommand(casePath+"/progress", map[string]string{"event": "departed"}, winner.access, newID(t), 2).want(t, http.StatusOK)
	assertStatus("in_progress")
	f.assignmentCommand(casePath+"/release", map[string]string{"reason": "DEMO shift ended"}, winner.access, newID(t), 3).want(t, http.StatusOK)
	wantError(t, resolve(recipient.access), http.StatusNotFound, "NOT_FOUND")
	f.assignmentCommand(casePath+"/complete", map[string]string{"outcome": "assistance_provided", "outcome_note": "DEMO help provided"},
		owner, newID(t), 4).want(t, http.StatusOK)
	assertStatus("completed")
	assertInboxCase(t, assertInbox(t, f.inbox(recipient.access, ""), id).Items[0], "eligible_case_opened", "")

	f.exec(t, "UPDATE public.responder_profiles SET availability = 'paused' WHERE user_id = $1", recipient.id)
	wantError(t, resolve(recipient.access), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "UPDATE public.responder_profiles SET availability = 'available' WHERE user_id = $1", recipient.id)
	f.exec(t, "INSERT INTO public.user_blocks (blocker_id, blocked_user_id) VALUES ($1, $2)", reporter, recipient.id)
	wantError(t, resolve(recipient.access), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "DELETE FROM public.user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2", reporter, recipient.id)
	f.exec(t, "UPDATE public.cases SET visibility = 'hidden' WHERE id = $1", item.ID)
	wantError(t, resolve(recipient.access), http.StatusNotFound, "NOT_FOUND")
	f.exec(t, "UPDATE public.cases SET visibility = 'listed', closed_at = statement_timestamp() - interval '8 days' WHERE id = $1", item.ID)
	wantError(t, resolve(recipient.access), http.StatusNotFound, "NOT_FOUND")
}

func (f caseTestFixture) dispatchNotice(t *testing.T, caseID, eventType string, generation int) string {
	t.Helper()
	var id string
	var captured int
	if err := f.db.QueryRow(f.ctx, `
		SELECT j.id, j.dispatch_generation FROM public.outbox_jobs j
		JOIN public.case_events e ON e.id = j.event_id
		WHERE e.case_id = $1 AND e.type = $2 AND j.kind = 'evaluate_case_dispatch'`, caseID, eventType).
		Scan(&id, &captured); err != nil || captured != generation {
		t.Fatalf("dispatch job did not snapshot generation %d", generation)
	}
	return id
}

func (f caseMessageFixture) queueMessageNotice(t *testing.T, sender responderActor) string {
	t.Helper()
	message := f.send(t, caseMessageCommand{f.assignment, newID(t), "DEMO private inbox probe"}, sender, newID(t))
	var id string
	if err := f.db.QueryRow(f.ctx, `
		SELECT j.id FROM public.outbox_jobs j JOIN public.case_messages m ON m.event_id = j.event_id
		WHERE m.id = $1 AND j.kind = 'case_message'`, message.ID).Scan(&id); err != nil {
		t.Fatal("message did not enqueue its notification job")
	}
	return id
}

func (f caseTestFixture) noticeID(t *testing.T, jobID, recipient string) string {
	t.Helper()
	var id string
	if err := f.db.QueryRow(f.ctx, `
		SELECT n.id FROM public.in_app_notifications n JOIN public.outbox_jobs j ON j.event_id = n.event_id
		WHERE j.id = $1 AND n.recipient_id = $2 AND n.channel = 'in_app'`, jobID, recipient).Scan(&id); err != nil {
		t.Fatal("expected the notification to be delivered to the intended recipient")
	}
	return id
}

func (f caseTestFixture) prioritizeNotice(t *testing.T, jobID string) {
	t.Helper()
	f.exec(t, "UPDATE public.outbox_jobs SET available_at = TIMESTAMPTZ '2000-01-01 00:00:00+00' WHERE id = $1", jobID)
}

func (f caseTestFixture) claimNotice(t *testing.T, jobID string) notifications.Lease {
	t.Helper()
	f.prioritizeNotice(t, jobID)
	return f.claimNextNotice(t, jobID)
}

func (f caseTestFixture) claimNextNotice(t *testing.T, jobID string) notifications.Lease {
	t.Helper()
	jobs, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Claim(f.ctx, 1)
	if err != nil || len(jobs) != 1 || jobs[0].ID.String() != jobID || !jobs[0].LeaseToken.Valid {
		t.Fatal("worker did not claim the expected notification job with a lease token")
	}
	return jobs[0]
}

func (f caseTestFixture) deliverNotice(t *testing.T, jobID string) {
	t.Helper()
	f.processNotice(t, f.claimNotice(t, jobID))
}

func (f caseTestFixture) processNotice(t *testing.T, lease notifications.Lease) {
	t.Helper()
	if err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Deliver(f.ctx, lease); err != nil {
		t.Fatalf("notification processing failed: %v", err)
	}
}

func (f caseTestFixture) assertNoticeJob(t *testing.T, id, wantStatus string, wantAttempts, wantEffects int) {
	t.Helper()
	var status string
	var attempts, effects int
	var leased bool
	if err := f.db.QueryRow(f.ctx, `
		SELECT j.status, j.attempts, j.lease_until IS NOT NULL AND j.lease_token IS NOT NULL,
		    (SELECT count(*) FROM public.in_app_notifications n WHERE n.event_id = j.event_id)
		FROM public.outbox_jobs j WHERE j.id = $1`, id).Scan(&status, &attempts, &leased, &effects); err != nil {
		t.Fatal("could not inspect the claimed job and its delivery effects")
	}
	if status != wantStatus || attempts != wantAttempts || effects != wantEffects || leased != (status == "leased") {
		t.Fatalf("wanted job %s with %d attempts and %d effects, received %s with %d attempts and %d effects (lease present: %t)",
			wantStatus, wantAttempts, wantEffects, status, attempts, effects, leased)
	}
}

func (f caseTestFixture) testSerialNoticeClaims(t *testing.T) {
	chat := f.assignedChat(t)
	first := chat.queueMessageNotice(t, chat.reporter)
	second := chat.queueMessageNotice(t, chat.reporter)
	f.prioritizeNotice(t, first)
	f.exec(t, "UPDATE public.outbox_jobs SET available_at = TIMESTAMPTZ '2000-01-02 00:00:00+00' WHERE id = $1", second)

	var competing notifications.Lease
	err := pgx.BeginFunc(f.ctx, f.db, func(tx pgx.Tx) error {
		// Block delivery after the claim commits, without locking either job.
		if _, err := tx.Exec(f.ctx, "SELECT id FROM public.cases WHERE id = $1 FOR UPDATE", chat.item.ID); err != nil {
			return err
		}
		ctx, cancel := context.WithCancel(f.ctx)
		done := make(chan struct{})
		var count int
		var processErr error
		go func() {
			defer close(done)
			count, processErr = notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Process(ctx)
		}()
		defer func() {
			cancel()
			<-done
		}()

		wait, stop := context.WithTimeout(f.ctx, 3*time.Second)
		defer stop()
		for {
			var leased bool
			if err := f.db.QueryRow(wait, "SELECT status = 'leased' FROM public.outbox_jobs WHERE id = $1", first).Scan(&leased); err != nil {
				return err
			}
			if leased {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		f.assertNoticeJob(t, second, "pending", 0, 0)
		competing = f.claimNextNotice(t, second)
		cancel()
		<-done
		if count != 1 || !errors.Is(processErr, context.Canceled) {
			t.Fatal("canceled worker did not stop after its active claim")
		}
		return nil
	})
	if err != nil {
		t.Fatal("could not pause the first delivery during a competing claim")
	}
	f.assertNoticeJob(t, first, "leased", 1, 0)
	f.processNotice(t, competing)
	f.assertNoticeJob(t, second, "done", 1, 1)
	f.expireNoticeLease(t, first)
	f.deliverNotice(t, first)
	f.assertNoticeJob(t, first, "done", 2, 1)
}

func (f caseTestFixture) testNotificationLeaseRecovery(t *testing.T) {
	chat := f.assignedChat(t)
	first := chat.queueMessageNotice(t, chat.reporter)
	second := chat.queueMessageNotice(t, chat.reporter)
	f.prioritizeNotice(t, first)
	f.exec(t, "UPDATE public.outbox_jobs SET available_at = TIMESTAMPTZ '2000-01-02 00:00:00+00' WHERE id = $1", second)
	if err := pgx.BeginFunc(f.ctx, f.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(f.ctx, "SELECT id FROM public.outbox_jobs WHERE id = $1 FOR UPDATE", first); err != nil {
			return err
		}
		lease := f.claimNextNotice(t, second)
		f.processNotice(t, lease)
		return nil
	}); err != nil {
		t.Fatal("could not hold the earlier job lock during a competing claim")
	}
	f.assertNoticeJob(t, first, "pending", 0, 0)
	f.assertNoticeJob(t, second, "done", 1, 1)

	abandoned := f.claimNextNotice(t, first)
	f.assertNoticeJob(t, first, "leased", 1, 0)
	f.expireNoticeLease(t, first)
	f.processNotice(t, abandoned)
	f.assertNoticeJob(t, first, "leased", 1, 0)
	recovered := f.claimNextNotice(t, first)
	if recovered.LeaseToken == abandoned.LeaseToken || recovered.Attempts != abandoned.Attempts+1 {
		t.Fatal("expired job did not receive a new fence and count its recovery attempt")
	}
	f.processNotice(t, abandoned)
	f.assertNoticeJob(t, first, "leased", 2, 0)
	f.processNotice(t, recovered)
	f.assertNoticeJob(t, first, "done", 2, 1)
	id := f.noticeID(t, first, chat.assignee.id)

	// A worker that loses the completion result must leave the committed effect intact.
	f.processNotice(t, recovered)
	f.assertNoticeJob(t, first, "done", 2, 1)
	// Replay under a fresh fence also exercises the database's event-recipient uniqueness.
	f.exec(t, "UPDATE public.outbox_jobs SET status = 'pending' WHERE id = $1", first)
	f.deliverNotice(t, first)
	f.assertNoticeJob(t, first, "done", 3, 1)
	if f.noticeID(t, first, chat.assignee.id) != id {
		t.Fatal("reprocessing changed the committed notification ID")
	}
}

func (f caseTestFixture) testExhaustedNoticeClaim(t *testing.T) {
	chat := f.assignedChat(t)
	exhausted := chat.queueMessageNotice(t, chat.reporter)
	f.exec(t, "UPDATE public.outbox_jobs SET attempts = 4, available_at = '1901-01-02' WHERE id = $1", exhausted)
	last := f.claimNextNotice(t, exhausted)
	if last.Attempts != 5 {
		t.Fatal("final lease did not consume the fifth attempt")
	}
	f.exec(t, "UPDATE public.outbox_jobs SET lease_until = '1901-01-02' WHERE id = $1", exhausted)

	next := chat.queueMessageNotice(t, chat.reporter)
	future := chat.queueMessageNotice(t, chat.reporter)
	excluded := chat.queueMessageNotice(t, chat.reporter)
	f.exec(t, "UPDATE public.outbox_jobs SET available_at = '1901-01-03' WHERE id = $1", next)
	f.exec(t, "UPDATE public.outbox_jobs SET available_at = clock_timestamp() + interval '1 hour' WHERE id = $1", future)
	// Model a due record of the historical operator kind, not normal inbox work.
	f.exec(t, "UPDATE public.outbox_jobs SET kind = 'operator_case_blocked', available_at = '1901-01-01' WHERE id = $1", excluded)

	outbox := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker())
	if jobs, err := outbox.Claim(f.ctx, 1); err != nil || len(jobs) != 0 {
		t.Fatalf("exhausted selection should return no lease despite the next due job: %v", err)
	}
	f.assertNoticeJob(t, exhausted, "failed", 5, 0)
	var exhaustedFenceCleared bool
	if err := f.db.QueryRow(f.ctx, `SELECT lease_until IS NULL AND lease_token IS NULL AND last_error_code = 'ATTEMPTS_EXHAUSTED'
		FROM public.outbox_jobs WHERE id = $1`, exhausted).Scan(&exhaustedFenceCleared); err != nil || !exhaustedFenceCleared {
		t.Fatalf("exhaustion did not clear the fence and store the expected error code: %v", err)
	}
	f.assertNoticeJob(t, next, "pending", 0, 0)

	var before, after, until time.Time
	if err := f.db.QueryRow(f.ctx, "SELECT clock_timestamp()").Scan(&before); err != nil {
		t.Fatal(err)
	}
	claimed := f.claimNextNotice(t, next)
	var event, token string
	if err := f.db.QueryRow(f.ctx, `SELECT event_id::text, lease_token::text, lease_until, clock_timestamp()
		FROM public.outbox_jobs WHERE id = $1`, next).Scan(&event, &token, &until, &after); err != nil ||
		claimed.EventID.String() != event || claimed.LeaseToken.String() != token || claimed.Attempts != 1 ||
		until.Before(before.Add(30*time.Second)) || until.After(after.Add(30*time.Second)) {
		t.Fatalf("claim did not return the persisted event, token, first attempt and 30-second deadline: %v", err)
	}
	f.assertNoticeJob(t, next, "leased", 1, 0)
	f.processNotice(t, claimed)
	f.assertNoticeJob(t, next, "done", 1, 1)

	ctx, cancel := context.WithTimeout(f.ctx, 3*time.Second)
	defer cancel()
	if err := pgx.BeginFunc(ctx, f.db, func(tx pgx.Tx) error {
		// Exclude unrelated synthetic work from this assertion without changing it.
		if _, err := tx.Exec(ctx, "SELECT id FROM public.outbox_jobs WHERE id NOT IN ($1, $2) FOR UPDATE", future, excluded); err != nil {
			return err
		}
		jobs, err := outbox.Claim(ctx, 1)
		if err != nil {
			return err
		}
		if len(jobs) != 0 {
			return errors.New("claim returned a lease for future or excluded work")
		}
		return nil
	}); err != nil {
		t.Fatalf("future or excluded outbox rows were not left alone: %v", err)
	}
	f.assertNoticeJob(t, future, "pending", 0, 0)
	f.assertNoticeJob(t, excluded, "pending", 0, 0)
}

func (f caseTestFixture) testNotificationLateLeaseExpiry(t *testing.T) {
	chat := f.assignedChat(t)
	jobID := chat.queueMessageNotice(t, chat.reporter)
	lease := f.claimNotice(t, jobID)
	f.assertNoticeJob(t, jobID, "leased", 1, 0)
	leaseUntil := func(t *testing.T) time.Time {
		t.Helper()
		var token string
		var until time.Time
		if err := f.db.QueryRow(f.ctx, "SELECT lease_token::text, lease_until FROM public.outbox_jobs WHERE id = $1", jobID).
			Scan(&token, &until); err != nil || token != lease.LeaseToken.String() {
			t.Fatalf("expected the original lease token and deadline, got %v", err)
		}
		return until
	}
	originalUntil := leaseUntil(t)
	t.Run("late fence rolls back the notice", func(t *testing.T) {
		// Sequences do not roll back. This test-only witness proves that the
		// transaction inserted the inbox row and changed the lease before
		// Deliver returned a benign lease loss.
		f.caseDDL(t, "CREATE SEQUENCE public.demo_notice_ack_expiry")
		t.Cleanup(func() { f.caseDDL(t, "DROP SEQUENCE public.demo_notice_ack_expiry") })
		f.caseDDL(t, `CREATE FUNCTION public.demo_expire_notice_before_ack() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				UPDATE public.outbox_jobs SET lease_until = clock_timestamp()
				WHERE id = TG_ARGV[0]::uuid AND event_id = NEW.event_id AND status = 'leased';
				IF NOT FOUND THEN
					RAISE EXCEPTION 'DEMO acknowledgement fixture did not find its lease';
				END IF;
				PERFORM nextval('public.demo_notice_ack_expiry');
				RETURN NEW;
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_expire_notice_before_ack()") })
		// All IDs below come from UUIDs in the synthetic database.
		f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_expire_notice_before_ack AFTER INSERT ON public.in_app_notifications
			FOR EACH ROW WHEN (NEW.event_id = '%s'::uuid AND NEW.recipient_id = '%s'::uuid AND NEW.type = 'case_message_received')
			EXECUTE FUNCTION public.demo_expire_notice_before_ack('%s')`, lease.EventID.String(), chat.assignee.id, jobID))
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_expire_notice_before_ack ON public.in_app_notifications") })

		f.processNotice(t, lease)
		var expired bool
		if err := f.db.QueryRow(f.ctx, "SELECT is_called FROM public.demo_notice_ack_expiry").Scan(&expired); err != nil || !expired {
			t.Fatalf("fixture did not expire the lease after a real inbox insert: %v", err)
		}
		f.assertNoticeJob(t, jobID, "leased", 1, 0)
		if !leaseUntil(t).Equal(originalUntil) {
			t.Fatal("lease loss committed the synthetic expiry")
		}
		assertInbox(t, f.inbox(chat.assignee.access, ""))
	})

	f.processNotice(t, lease)
	f.assertNoticeJob(t, jobID, "done", 1, 1)
	var fieldsCleared bool
	if err := f.db.QueryRow(f.ctx, `SELECT lease_until IS NULL AND lease_token IS NULL AND last_error_code IS NULL
		FROM public.outbox_jobs WHERE id = $1`, jobID).Scan(&fieldsCleared); err != nil || !fieldsCleared {
		t.Fatalf("successful acknowledgement did not clear the fence and error: %v", err)
	}
	id := f.noticeID(t, jobID, chat.assignee.id)
	f.processNotice(t, lease)
	f.assertNoticeJob(t, jobID, "done", 1, 1)
	page := assertInbox(t, f.inbox(chat.assignee.access, ""), id)
	assertInboxCase(t, page.Items[0], "case_message_received", chat.item.ID)
}

func (f caseTestFixture) expireNoticeLease(t *testing.T, jobID string) {
	t.Helper()
	f.exec(t, "UPDATE public.outbox_jobs SET lease_until = TIMESTAMPTZ '1999-12-31 00:00:00+00' WHERE id = $1", jobID)
}

func (f caseTestFixture) testNotificationRetryFence(t *testing.T) {
	chat := f.assignedChat(t)
	jobID := chat.queueMessageNotice(t, chat.reporter)
	outbox := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker())
	retry := func(lease notifications.Lease, delay int32) error {
		return outbox.Retrier.RetryCaseJob(f.ctx, casecontract.OutboxRetry{
			JobID: lease.ID, LeaseToken: lease.LeaseToken, MaxAttempts: 5, DelayMillis: delay,
		})
	}
	snapshot := func() string {
		t.Helper()
		var row string
		if err := f.db.QueryRow(f.ctx, "SELECT to_jsonb(j)::text FROM public.outbox_jobs j WHERE id = $1", jobID).Scan(&row); err != nil {
			t.Fatalf("could not snapshot the full synthetic outbox row: %v", err)
		}
		return row
	}

	old := f.claimNotice(t, jobID)
	f.expireNoticeLease(t, jobID)
	expired := snapshot()
	if err := retry(old, 3311); err != nil || snapshot() != expired {
		t.Fatalf("retry with the current but expired token was not a no-op: %v", err)
	}

	current := f.claimNextNotice(t, jobID)
	if !current.LeaseToken.Valid || current.LeaseToken == old.LeaseToken ||
		current.EventID != old.EventID || current.Attempts != old.Attempts+1 {
		t.Fatal("reclaim did not give the same event a new valid token and one additional attempt")
	}
	reclaimed := snapshot()
	if err := retry(old, 3311); err != nil || snapshot() != reclaimed {
		t.Fatalf("retry with the replaced token modified a current lease: %v", err)
	}

	const delay = 2731
	window := time.Duration(delay) * time.Millisecond
	var before, after, available time.Time
	if err := f.db.QueryRow(f.ctx, "SELECT clock_timestamp()").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := retry(current, delay); err != nil {
		t.Fatalf("retry with a live token failed: %v", err)
	}
	var fencesCleared, sameEvent bool
	var code string
	if err := f.db.QueryRow(f.ctx, `SELECT available_at, clock_timestamp(),
			lease_until IS NULL AND lease_token IS NULL, event_id = $2, last_error_code
		FROM public.outbox_jobs WHERE id = $1`, jobID, current.EventID.String()).
		Scan(&available, &after, &fencesCleared, &sameEvent, &code); err != nil || !fencesCleared || !sameEvent ||
		code != "DELIVERY_FAILED" || available.Before(before.Add(window)) || available.After(after.Add(window)) {
		t.Fatalf("retry did not preserve the event and write the exact delay, error and cleared fences: %v", err)
	}
	f.assertNoticeJob(t, jobID, "pending", int(current.Attempts), 0)
	retried := snapshot()
	if err := retry(current, 9929); err != nil || snapshot() != retried {
		t.Fatalf("retry with a spent token changed its recorded result: %v", err)
	}

	// Release the test schedule after observing it, so later cohorts see no pending fixture work.
	f.deliverNotice(t, jobID)
	f.assertNoticeJob(t, jobID, "done", int(current.Attempts)+1, 1)
}

func (f caseTestFixture) testNotificationRetry(t *testing.T) {
	chat := f.assignedChat(t)
	retry := chat.queueMessageNotice(t, chat.reporter)
	t.Run("retry after the delivery transaction rolls back", func(t *testing.T) {
		f.failNoticeCompletion(t, retry)
		started := time.Now()
		f.failNoticeBatch(t, retry)
		f.assertNoticeJob(t, retry, "pending", 1, 0)
		f.assertNoticeRetryScheduled(t, retry, started.Add(500*time.Millisecond))
	})
	f.deliverNotice(t, retry)
	f.assertNoticeJob(t, retry, "done", 2, 1)

	exhausted := chat.queueMessageNotice(t, chat.reporter)
	t.Run("exhausted attempts are retained without effects", func(t *testing.T) {
		f.failNoticeCompletion(t, exhausted)
		for attempt := 1; attempt < 5; attempt++ {
			started := time.Now()
			f.failNoticeBatch(t, exhausted)
			f.assertNoticeJob(t, exhausted, "pending", attempt, 0)
			minimumDelay := 500 * time.Millisecond << (attempt - 1)
			f.assertNoticeRetryScheduled(t, exhausted, started.Add(minimumDelay))
		}
		f.failNoticeBatch(t, exhausted)
		f.assertNoticeJob(t, exhausted, "failed", 5, 0)
	})
	f.prioritizeNotice(t, exhausted)
	if _, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Process(f.ctx); err != nil {
		t.Fatal("worker failed while checking for due jobs after exhaustion")
	}
	f.assertNoticeJob(t, exhausted, "failed", 5, 0)

	abandoned := chat.queueMessageNotice(t, chat.reporter)
	f.exec(t, "UPDATE public.outbox_jobs SET attempts = 4 WHERE id = $1", abandoned)
	f.claimNotice(t, abandoned)
	f.assertNoticeJob(t, abandoned, "leased", 5, 0)
	f.expireNoticeLease(t, abandoned)
	if jobs, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Claim(f.ctx, 1); err != nil || len(jobs) != 0 {
		t.Fatal("worker reissued a lease beyond the retry budget")
	}
	f.assertNoticeJob(t, abandoned, "failed", 5, 0)
}

func (f caseTestFixture) failNoticeCompletion(t *testing.T, jobID string) {
	t.Helper()
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_notice_completion() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'DEMO notification completion failure';
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_notice_completion()") })
	// The fixture obtains jobID from an outbox uuid column. The failure occurs
	// after the inbox insert and exercises rollback of the completed effects.
	f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_fail_notice_completion BEFORE UPDATE ON public.outbox_jobs
		FOR EACH ROW WHEN (NEW.id = '%s'::uuid AND NEW.status = 'done')
		EXECUTE FUNCTION public.demo_fail_notice_completion()`, jobID))
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_notice_completion ON public.outbox_jobs") })
}

func (f caseTestFixture) failNoticeBatch(t *testing.T, jobID string) {
	t.Helper()
	f.prioritizeNotice(t, jobID)
	if count, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Process(f.ctx); count == 0 || err == nil {
		t.Fatal("worker batch did not encounter the injected delivery failure")
	}
}

func (f caseTestFixture) assertNoticeRetryScheduled(t *testing.T, id string, earliestRetry time.Time) {
	t.Helper()
	var nextAttempt time.Time
	var errorCode string
	if err := f.db.QueryRow(f.ctx, "SELECT available_at, last_error_code FROM public.outbox_jobs WHERE id = $1", id).
		Scan(&nextAttempt, &errorCode); err != nil {
		t.Fatal("retry did not record its schedule and error code")
	}
	if nextAttempt.Before(earliestRetry) || errorCode != "DELIVERY_FAILED" {
		t.Fatal("worker retry bypassed exponential backoff or retained the database error text")
	}
}
