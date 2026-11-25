package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestBlockPairIntegration(t *testing.T) {
	if os.Getenv("ASOS_PAIR_BLOCKS") != "1" {
		t.Skip("requires the isolated Compose API, PostGIS and Mailpit services")
	}
	t.Run("directional edges, target proof and stale receipts", func(t *testing.T) {
		newCaseTestFixture(t, true).testDirectionalBlocks(t)
	})
	t.Run("releases both directions, filters replay and revokes old grants", func(t *testing.T) {
		newCaseTestFixture(t, true).testBlockReleasesAssignments(t)
	})
	t.Run("serializes with a claim when the pair has no active assignment", func(t *testing.T) {
		newCaseTestFixture(t, true).testBlockClaimRace(t)
	})
	t.Run("reciprocal blocks complete and release the assignment once", func(t *testing.T) {
		newCaseTestFixture(t, true).testReciprocalBlockRace(t)
	})
	t.Run("serializes with a private message send", func(t *testing.T) {
		newCaseTestFixture(t, true).testBlockMessageRace(t)
	})
	t.Run("rolls back every case, the edge and receipt when the operator outbox fails", func(t *testing.T) {
		newCaseTestFixture(t, true).testBlockRollback(t)
	})
}

func (f caseTestFixture) block(actor responderActor, target, key string) response {
	return f.api(http.MethodPost, "/blocks", map[string]string{"blocked_user_id": target}, actor.access, key)
}

func (f caseTestFixture) unblock(actor responderActor, target, key string) response {
	return f.api(http.MethodDelete, "/blocks/"+target, nil, actor.access, key)
}

func assertBlockResult(t *testing.T, reply response, status string, caseIDs ...string) {
	t.Helper()
	assertCaseNoStore(t, reply)
	result := decode[caseObject](t, reply, http.StatusOK)
	assertCaseFields(t, result, "blocked", "affected_cases")
	var cases []caseObject
	if string(result["blocked"]) != "true" || json.Unmarshal(result["affected_cases"], &cases) != nil || cases == nil {
		t.Fatal("block result did not confirm the block and return an affected cases array")
	}
	var got []string
	for _, item := range cases {
		assertCaseFields(t, item, "id", "status")
		if caseString(item, "status") != status {
			t.Fatal("affected case did not return its current status")
		}
		got = append(got, caseString(item, "id"))
	}
	slices.Sort(got)
	want := slices.Clone(caseIDs)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("wanted %d authorized affected cases, got %d or different IDs", len(want), len(got))
	}
}

func assertUnblocked(t *testing.T, reply response) {
	t.Helper()
	reply.want(t, http.StatusNoContent)
	assertCaseNoStore(t, reply)
	if len(reply.body) != 0 {
		t.Fatal("unblock exposed response data")
	}
}

func (f caseTestFixture) blockID(t *testing.T, actor, target responderActor) string {
	t.Helper()
	var id string
	if err := f.db.QueryRow(f.ctx, `
		SELECT coalesce((SELECT id::text FROM public.user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2), '')
	`, actor.id, target.id).Scan(&id); err != nil {
		t.Fatal("could not read the stored directional block")
	}
	return id
}

func (f caseTestFixture) testDirectionalBlocks(t *testing.T) {
	chat := f.assignedChat(t)
	owner, assignee := chat.reporter, chat.assignee
	unrelated := f.newAssignmentResponder(t, chat.publication.Location)
	missingID, blockKey, deleteKey := newID(t), newID(t), newID(t)
	wantError(t, f.block(responderActor{}, assignee.id, blockKey), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, f.block(owner, assignee.id, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	wantError(t, f.block(owner, owner.id, blockKey), http.StatusBadRequest, "VALIDATION_FAILED")
	for _, target := range []string{unrelated.id, missingID} {
		wantError(t, f.block(owner, target, blockKey), http.StatusNotFound, "NOT_FOUND")
		assertUnblocked(t, f.unblock(owner, target, newID(t)))
	}

	assertBlockResult(t, f.block(owner, assignee.id, blockKey), "open", chat.item.ID)
	first := f.blockID(t, owner, assignee)
	if first == "" || f.blockID(t, assignee, owner) != "" {
		t.Fatal("creating a block did not store exactly the caller's edge")
	}
	after := f.readLifecycleFacts(t, chat.item.ID)
	assertBlockResult(t, f.block(owner, assignee.id, blockKey), "open", chat.item.ID)
	assertBlockResult(t, f.block(owner, assignee.id, newID(t)), "")
	wantError(t, f.block(owner, unrelated.id, blockKey), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	f.assertLifecycleFacts(t, chat.item.ID, after)
	if f.blockID(t, owner, assignee) != first {
		t.Fatal("repeated block changed its generation")
	}

	// The recent assignment proves interaction in both directions, even after release.
	assertBlockResult(t, f.block(assignee, owner.id, blockKey), "")
	reverse := f.blockID(t, assignee, owner)
	if reverse == "" || reverse == first {
		t.Fatal("the reverse edge did not get its own generation")
	}
	assertUnblocked(t, f.unblock(owner, assignee.id, deleteKey))
	assertUnblocked(t, f.unblock(owner, assignee.id, deleteKey))
	if f.blockID(t, owner, assignee) != "" || f.blockID(t, assignee, owner) != reverse {
		t.Fatal("unblock did not remove only the caller's edge")
	}
	wantError(t, f.assignmentCommand(chat.path+"/claim", nil, assignee.access, newID(t), after.version),
		http.StatusForbidden, "ACCESS_DENIED")
	wantError(t, f.block(owner, assignee.id, blockKey), http.StatusConflict, "BLOCK_STATE_CHANGED")

	assertBlockResult(t, f.block(owner, assignee.id, newID(t)), "")
	second := f.blockID(t, owner, assignee)
	if second == "" || second == first {
		t.Fatal("a block created after removal reused the old generation")
	}
	wantError(t, f.block(owner, assignee.id, blockKey), http.StatusConflict, "BLOCK_STATE_CHANGED")
	assertUnblocked(t, f.unblock(owner, assignee.id, deleteKey))
	assertUnblocked(t, f.unblock(assignee, owner.id, blockKey))
	if f.blockID(t, owner, assignee) != second || f.blockID(t, assignee, owner) != "" {
		t.Fatal("a stale delete replay removed a later edge")
	}
	assertUnblocked(t, f.unblock(owner, assignee.id, newID(t)))
	f.assertLifecycleFacts(t, chat.item.ID, after)

	f.exec(t, `
		UPDATE public.case_assignments
		SET started_at = started_at - interval '91 days', ended_at = ended_at - interval '91 days'
		WHERE id = $1
	`, chat.assignment)
	wantError(t, f.block(owner, assignee.id, newID(t)), http.StatusNotFound, "NOT_FOUND")
}

func (f caseTestFixture) additionalPairChat(t *testing.T, reporter, assignee responderActor) caseMessageFixture {
	t.Helper()
	body := f.publication(t)
	item := f.assertPublished(t, f.createCase(body, reporter.access, newID(t)), reporter.id, body)
	path := "/cases/" + item.ID
	assignment := assertPrivateAssignmentResponse(t, f.assignmentCommand(path+"/claim", nil, assignee.access, newID(t), item.Version),
		item, assignee.id, item.Version+1)
	return caseMessageFixture{caseTestFixture: f, item: item, publication: body, reporter: reporter, assignee: assignee,
		assignment: assignment, path: path}
}

func (f caseTestFixture) testBlockReleasesAssignments(t *testing.T) {
	chat := f.assignedChat(t)
	f.seedApprovedAssignmentResponder(t, chat.reporter.id, chat.publication.Location)
	reciprocal := f.additionalPairChat(t, chat.assignee, chat.reporter)
	other := f.newAssignmentResponder(t, chat.publication.Location)
	unrelated := f.additionalPairChat(t, chat.assignee, other)

	reporterMessage := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO pending message"}, chat.reporter, newID(t))
	command := caseMessageCommand{chat.assignment, newID(t), "DEMO leased message"}
	sendKey := newID(t)
	assigneeMessage := chat.send(t, command, chat.assignee, sendKey)
	cursor := assertMessagePage(t, chat.list(chat.assignee, ""), assigneeMessage.ID, reporterMessage.ID).After
	otherMessage := unrelated.send(t, caseMessageCommand{unrelated.assignment, newID(t), "DEMO unaffected message"}, other, newID(t))
	f.delayMessageJob(t, reporterMessage.ID, "pending")
	f.delayMessageJob(t, assigneeMessage.ID, "leased")
	f.delayMessageJob(t, otherMessage.ID, "pending")

	firstBefore := f.readLifecycleFacts(t, chat.item.ID)
	reciprocalBefore := f.readLifecycleFacts(t, reciprocal.item.ID)
	unrelatedBefore := f.readLifecycleFacts(t, unrelated.item.ID)
	key := newID(t)
	assertBlockResult(t, f.block(chat.assignee, chat.reporter.id, key), "open", chat.item.ID, reciprocal.item.ID)
	f.assertBlockedAssignment(t, chat, firstBefore)
	f.assertBlockedAssignment(t, reciprocal, reciprocalBefore)
	f.assertLifecycleFacts(t, unrelated.item.ID, unrelatedBefore)
	f.assertMessageJob(t, reporterMessage.ID, "superseded", "RELATIONSHIP_BLOCKED")
	f.assertMessageJob(t, assigneeMessage.ID, "superseded", "RELATIONSHIP_BLOCKED")
	f.assertMessageJob(t, otherMessage.ID, "pending", "")

	assertSafeAssignmentResponse(t, f.api(http.MethodGet, chat.path, nil, chat.assignee.access, ""), chat.item, "open")
	wantError(t, chat.list(chat.assignee, "?after_cursor="+url.QueryEscape(cursor)), http.StatusNotFound, "NOT_FOUND")
	wantError(t, chat.post(command, chat.assignee, sendKey), http.StatusNotFound, "NOT_FOUND")
	assertMessagePage(t, chat.list(chat.reporter, ""))
	assertBlockResult(t, f.block(chat.assignee, chat.reporter.id, key), "open", chat.item.ID, reciprocal.item.ID)

	// Re-evaluate both visibility and status of affected cases on a matching retry.
	f.exec(t, "UPDATE public.cases SET visibility = 'restricted' WHERE id = $1", chat.item.ID)
	wantError(t, f.api(http.MethodGet, chat.path, nil, chat.assignee.access, ""), http.StatusNotFound, "NOT_FOUND")
	newAssignment := assertPrivateAssignmentResponse(t, f.assignmentCommand(reciprocal.path+"/claim", nil, other.access, newID(t),
		reciprocalBefore.version+1), reciprocal.item, other.id, reciprocalBefore.version+2)
	if newAssignment == reciprocal.assignment {
		t.Fatal("an unrelated responder reused the revoked grant")
	}
	assertBlockResult(t, f.block(chat.assignee, chat.reporter.id, key), "accepted", reciprocal.item.ID)

	assertUnblocked(t, f.unblock(chat.assignee, chat.reporter.id, newID(t)))
	f.exec(t, "UPDATE public.cases SET visibility = 'listed' WHERE id = $1", chat.item.ID)
	wantError(t, chat.list(chat.assignee, ""), http.StatusNotFound, "NOT_FOUND")
	reclaimed := assertPrivateAssignmentResponse(t, f.assignmentCommand(chat.path+"/claim", nil, chat.assignee.access, newID(t),
		firstBefore.version+1), chat.item, chat.assignee.id, firstBefore.version+2)
	if reclaimed == chat.assignment {
		t.Fatal("an explicit reclaim restored the revoked assignment")
	}
	assertMessagePage(t, chat.list(chat.assignee, ""))
	wantError(t, chat.list(chat.assignee, "?after_cursor="+url.QueryEscape(cursor)), http.StatusBadRequest, "VALIDATION_FAILED")
	f.assertMessageJob(t, assigneeMessage.ID, "superseded", "RELATIONSHIP_BLOCKED")
}

func (f caseTestFixture) assertBlockedAssignment(t *testing.T, chat caseMessageFixture, before lifecycleFacts) {
	t.Helper()
	after := f.readLifecycleFacts(t, chat.item.ID)
	if after.status != "open" || after.version != before.version+1 || after.dispatch != before.dispatch+1 ||
		after.activeAssignments != 0 || after.activeAssignment != "" || after.events != before.events+1 {
		t.Fatal("block did not release the case and advance its state and dispatch once")
	}
	var released, jobsLinked bool
	if err := f.db.QueryRow(f.ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM public.case_assignments
		    WHERE case_id = $1 AND id = $2 AND ended_at IS NOT NULL AND NOT share_reporter_phone
		), EXISTS (
		    SELECT 1 FROM public.case_events e JOIN public.outbox_jobs j ON j.event_id = e.id
		    WHERE e.case_id = $1 AND e.assignment_id = $2 AND e.type = 'assignment_released'
		      AND e.safe_payload = '{}'::jsonb AND j.kind IN ('operator_case_blocked', 'evaluate_case_dispatch')
		    GROUP BY e.id HAVING count(*) = 2 AND count(DISTINCT j.kind) = 2
		)
	`, chat.item.ID, chat.assignment).Scan(&released, &jobsLinked); err != nil || !released || !jobsLinked || after.jobs != before.jobs+2 {
		t.Fatal("block did not end the grant and link the operator and dispatch jobs to a safe release event")
	}
	if f.operatorTaskCount(t, chat.item.ID, "assignment_handoff") != 1 {
		t.Fatal("block did not publish a handoff in the operator queue")
	}
}

func (f caseTestFixture) delayMessageJob(t *testing.T, messageID, status string) {
	t.Helper()
	f.exec(t, `
		UPDATE public.outbox_jobs j
		SET available_at = statement_timestamp() + interval '1 day', status = $2,
		    lease_until = CASE WHEN $2 = 'leased' THEN statement_timestamp() + interval '1 day' END,
		    lease_token = CASE WHEN $2 = 'leased' THEN gen_random_uuid() END
		FROM public.case_messages m
		WHERE m.id = $1 AND j.event_id = m.event_id AND j.kind = 'case_message'
	`, messageID, status)
}

func (f caseTestFixture) assertMessageJob(t *testing.T, messageID, status, errorCode string) {
	t.Helper()
	var matches int
	if err := f.db.QueryRow(f.ctx, `
		SELECT count(*) FROM public.outbox_jobs j JOIN public.case_messages m ON m.event_id = j.event_id
		WHERE m.id = $1 AND j.kind = 'case_message' AND j.status = $2
		  AND coalesce(j.last_error_code, '') = $3 AND (j.lease_until IS NOT NULL) = ($2 = 'leased')
		  AND (j.lease_token IS NOT NULL) = ($2 = 'leased')
	`, messageID, status, errorCode).Scan(&matches); err != nil || matches != 1 {
		t.Fatalf("expected one message job in %s state with its corresponding lease and error code", status)
	}
}

func (f caseTestFixture) testBlockClaimRace(t *testing.T) {
	chat := f.assignedChat(t)
	f.assignmentCommand(chat.path+"/release", map[string]string{"reason": "DEMO ended assignment"},
		chat.assignee.access, newID(t), 2).want(t, http.StatusOK)
	body := f.publication(t)
	item := f.assertPublished(t, f.createCase(body, chat.reporter.access, newID(t)), chat.reporter.id, body)
	path := "/cases/" + item.ID
	holding := f.holdBlockCase(t, item.ID)
	defer holding.Rollback(f.ctx)

	claimKey, blockKey := newID(t), newID(t)
	claim, block := make(chan response, 1), make(chan response, 1)
	go func() {
		claim <- f.assignmentCommand(path+"/claim", nil, chat.assignee.access, claimKey, item.Version)
	}()
	claimPID := f.waitForBlockProbe(t, holding.Conn().PgConn().PID(), claim)
	go func() {
		block <- f.block(chat.reporter, chat.assignee.id, blockKey)
	}()
	f.waitForBlockProbe(t, claimPID, block)
	if err := holding.Commit(f.ctx); err != nil {
		t.Fatal("could not release the test case lock")
	}

	assignment := assertPrivateAssignmentResponse(t, <-claim, item, chat.assignee.id, item.Version+1)
	assertBlockResult(t, <-block, "open", item.ID)
	f.assertBlockedAssignment(t, caseMessageFixture{item: item, assignment: assignment},
		lifecycleFacts{version: item.Version + 1, dispatch: 1, events: 2, jobs: 2})
	assertSafeAssignmentResponse(t, f.assignmentCommand(path+"/claim", nil, chat.assignee.access, claimKey, item.Version), item, "open")
	wantError(t, f.assignmentCommand(path+"/claim", nil, chat.assignee.access, newID(t), item.Version+2),
		http.StatusForbidden, "ACCESS_DENIED")
}

func (f caseTestFixture) testReciprocalBlockRace(t *testing.T) {
	chat := f.assignedChat(t)
	before := f.readLifecycleFacts(t, chat.item.ID)
	holding := f.holdBlockCase(t, chat.item.ID)
	defer holding.Rollback(f.ctx)

	key := newID(t)
	first, reverse := make(chan response, 1), make(chan response, 1)
	go func() {
		first <- f.block(chat.reporter, chat.assignee.id, key)
	}()
	firstPID := f.waitForBlockProbe(t, holding.Conn().PgConn().PID(), first)
	go func() {
		reverse <- f.block(chat.assignee, chat.reporter.id, key)
	}()
	f.waitForBlockProbe(t, firstPID, reverse)
	if err := holding.Commit(f.ctx); err != nil {
		t.Fatal("could not release the test case lock")
	}

	assertBlockResult(t, <-first, "open", chat.item.ID)
	assertBlockResult(t, <-reverse, "")
	f.assertBlockedAssignment(t, chat, before)
	if f.blockID(t, chat.reporter, chat.assignee) == "" || f.blockID(t, chat.assignee, chat.reporter) == "" {
		t.Fatal("concurrent reciprocal commands did not commit both directional edges")
	}
}

func (f caseTestFixture) holdBlockCase(t *testing.T, id string) pgx.Tx {
	t.Helper()
	tx, err := f.db.Begin(f.ctx)
	if err != nil {
		t.Fatal("could not begin the test case lock transaction")
	}
	if _, err := tx.Exec(f.ctx, "SELECT id FROM public.cases WHERE id = $1 FOR UPDATE", id); err != nil {
		_ = tx.Rollback(f.ctx)
		t.Fatal("could not hold the case while the request obtains the pair lock")
	}
	return tx
}

func (f caseTestFixture) waitForBlockProbe(t *testing.T, blocker uint32, replied <-chan response) uint32 {
	t.Helper()
	wait, cancel := context.WithTimeout(f.ctx, time.Second)
	defer cancel()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var waiter uint32
		if err := f.db.QueryRow(wait, `
			SELECT coalesce((SELECT pid FROM pg_stat_activity WHERE $1::integer = ANY(pg_blocking_pids(pid)) LIMIT 1), 0)
		`, int32(blocker)).Scan(&waiter); err != nil {
			t.Fatal("could not observe the expected database lock contention")
		}
		if waiter != 0 {
			return waiter
		}
		select {
		case <-poll.C:
		case <-wait.Done():
			t.Fatal("request did not wait for the preceding transaction")
		case <-replied:
			t.Fatal("request completed before the preceding transaction committed")
		}
	}
}

func (f caseTestFixture) testBlockMessageRace(t *testing.T) {
	chat := f.assignedChat(t)
	command := caseMessageCommand{chat.assignment, newID(t), "DEMO concurrent message"}
	sendKey, blockKey := newID(t), newID(t)
	start := make(chan struct{})
	send, block := make(chan response, 1), make(chan response, 1)
	go func() {
		<-start
		send <- chat.post(command, chat.reporter, sendKey)
	}()
	go func() {
		<-start
		block <- f.block(chat.assignee, chat.reporter.id, blockKey)
	}()
	close(start)
	assertBlockResult(t, <-block, "open", chat.item.ID)
	reply := <-send
	switch reply.status {
	case http.StatusCreated:
		message := decode[caseMessageView](t, reply, http.StatusCreated)
		f.assertMessageJob(t, message.ID, "superseded", "RELATIONSHIP_BLOCKED")
	case http.StatusConflict:
		wantError(t, reply, http.StatusConflict, "CASE_ASSIGNMENT_CHANGED")
		if facts := chat.countMessageWrites(t); facts.messages != 0 || facts.receipts != 0 {
			t.Fatal("a send that lost the race left a committed message or receipt")
		}
	default:
		t.Fatalf("unexpected HTTP status %d for a concurrent send", reply.status)
	}
	assertMessagePage(t, chat.list(chat.reporter, ""))
	wantError(t, chat.list(chat.assignee, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, chat.post(command, chat.reporter, sendKey), http.StatusConflict, "CASE_ASSIGNMENT_CHANGED")
}

func (f caseTestFixture) testBlockRollback(t *testing.T) {
	chat := f.assignedChat(t)
	second := f.additionalPairChat(t, chat.reporter, chat.assignee)
	msg := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO message retained on rollback"}, chat.reporter, newID(t))
	f.delayMessageJob(t, msg.ID, "leased")
	chatBefore := f.readLifecycleFacts(t, chat.item.ID)
	secondBefore := f.readLifecycleFacts(t, second.item.ID)
	key := newID(t)

	t.Run("failure after the first case was processed", func(t *testing.T) {
		f.caseDDL(t, `
			CREATE FUNCTION public.demo_fail_block_outbox() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF EXISTS (SELECT 1 FROM public.case_events WHERE id = NEW.event_id AND case_id = TG_ARGV[0]::uuid) THEN
					RAISE EXCEPTION 'DEMO block outbox failure';
				END IF;
				RETURN NEW;
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_block_outbox()") })
		f.caseDDL(t, `
			CREATE TRIGGER demo_fail_block_outbox BEFORE INSERT ON public.outbox_jobs
			FOR EACH ROW WHEN (NEW.kind = 'operator_case_blocked')
			EXECUTE FUNCTION public.demo_fail_block_outbox('`+max(chat.item.ID, second.item.ID)+`')`)
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_block_outbox ON public.outbox_jobs") })

		wantError(t, f.block(chat.reporter, chat.assignee.id, key), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		f.assertLifecycleFacts(t, chat.item.ID, chatBefore)
		f.assertLifecycleFacts(t, second.item.ID, secondBefore)
		if f.blockID(t, chat.reporter, chat.assignee) != "" {
			t.Fatal("the failed block committed its directional edge")
		}
		var receipts int
		if err := f.db.QueryRow(f.ctx, "SELECT count(*) FROM public.user_block_requests WHERE actor_id = $1", chat.reporter.id).
			Scan(&receipts); err != nil || receipts != 0 {
			t.Fatal("the failed block committed a request receipt")
		}
		f.assertMessageJob(t, msg.ID, "leased", "")
		assertMessagePage(t, chat.list(chat.assignee, ""), msg.ID)
	})

	assertBlockResult(t, f.block(chat.reporter, chat.assignee.id, key), "open", chat.item.ID, second.item.ID)
	f.assertBlockedAssignment(t, chat, chatBefore)
	f.assertBlockedAssignment(t, second, secondBefore)
	f.assertMessageJob(t, msg.ID, "superseded", "RELATIONSHIP_BLOCKED")
}
