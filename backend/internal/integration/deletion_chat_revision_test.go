package integration

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

func (f caseTestFixture) testErasureHistoricalChat(t *testing.T, request func(string, string) response) {
	t.Helper()
	chat, control := f.assignedChat(t), f.assignedChat(t)
	retained := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO retained reporter message"}, chat.reporter, newID(t))
	departing := chat.send(t, caseMessageCommand{chat.assignment, newID(t), "DEMO departing historical responder"}, chat.assignee, newID(t))
	controlMessage := control.send(t, caseMessageCommand{control.assignment, newID(t), "DEMO unrelated chat"}, control.reporter, newID(t))
	assertSafeAssignmentResponse(t, f.assignmentCommand(chat.path+"/release", map[string]string{"reason": "DEMO ended shift"},
		chat.assignee.access, newID(t), 2), chat.item, "open")
	target := chat.assignee.id
	assertCleanupDB(t, f, "fixture needs a former assignee with authored chat and no other case relationship",
		`SELECT NOT EXISTS(SELECT 1 FROM public.cases WHERE author_id=$1)
		AND NOT EXISTS(SELECT 1 FROM public.case_assignments WHERE responder_id=$1 AND ended_at IS NULL)
		AND (SELECT count(*)=1 FROM public.case_messages WHERE sender_id=$1 AND case_id=$2)
		AND NOT EXISTS(SELECT 1 FROM public.case_messages WHERE sender_id=$1 AND case_id<>$2)`, target, chat.item.ID)
	wantError(t, chat.list(chat.assignee, ""), 404, "NOT_FOUND")
	page := assertMessagePage(t, chat.list(chat.reporter, ""), departing.ID, retained.ID)
	controlPage := assertMessagePage(t, control.list(control.reporter, ""), controlMessage.ID)
	oldPoll := "?after_cursor=" + url.QueryEscape(page.After)
	controlPoll := "?after_cursor=" + url.QueryEscape(controlPage.After)
	assertMessagePage(t, chat.list(chat.reporter, oldPoll))

	var revision int64
	if err := f.db.QueryRow(f.ctx, "SELECT chat_moderation_revision FROM public.cases WHERE id=$1", chat.item.ID).Scan(&revision); err != nil {
		t.Fatal("could not read the historical chat revision")
	}
	snapshot := func(t *testing.T, id string, ignoreRevision bool) string {
		t.Helper()
		return chat.erasurePushSnapshot(t, `SELECT jsonb_build_array(
			CASE WHEN $2 THEN to_jsonb(c)-'chat_moderation_revision' ELSE jsonb_build_array(to_jsonb(c),c.xmin::text) END,
			(SELECT jsonb_agg(a ORDER BY a.id) FROM public.case_assignments a WHERE a.case_id=c.id),
			(SELECT jsonb_agg(m.id ORDER BY m.id) FROM public.case_messages m WHERE m.case_id=c.id))::text
			FROM public.cases c WHERE c.id=$1`, id, ignoreRevision)
	}
	original := snapshot(t, chat.item.ID, false)
	withoutRevision := snapshot(t, chat.item.ID, true)
	unrelated := snapshot(t, control.item.ID, false)
	key, record := newID(t), recipientMainJournalID(target)
	recipientJournalFile(t, record, false)
	remove := f.failChatRevisionJournal(t, target, chat.item.ID, revision)
	request(target, key).want(t, http.StatusServiceUnavailable)
	assertCleanupDB(t, f, "revision did not precede the real account mark and journal fault",
		"SELECT (SELECT last_value=1 AND is_called FROM public.demo_erasure_chat_order) AND (SELECT last_value=1 AND is_called FROM public.demo_erasure_chat_late)")
	if snapshot(t, chat.item.ID, false) != original || snapshot(t, control.item.ID, false) != unrelated {
		t.Fatal("failed request changed the physical case, historical assignment or message rows")
	}
	assertCleanupDB(t, f, "failed chat intake persisted an account/job/receipt",
		`SELECT EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=$1 AND status='active')
		AND NOT EXISTS(SELECT 1 FROM public.deletion_jobs WHERE account_id=$1)
		AND NOT EXISTS(SELECT 1 FROM public.privacy_journal_entries WHERE id=$2)
		AND NOT EXISTS(SELECT 1 FROM public.staff_directory_requests WHERE operation='delete_account' AND result_id=$1)
		AND NOT EXISTS(SELECT 1 FROM public.staff_audit_events WHERE action='request_deletion' AND target_id=$1)`, target, record)
	recipientJournalFile(t, record, false)
	f.api(http.MethodGet, "/me", nil, chat.assignee.access, "").want(t, http.StatusOK)
	assertMessagePage(t, chat.list(chat.reporter, oldPoll))
	remove()

	first := request(target, key)
	assertDeletionReceipt(t, first)
	file := recipientJournalFile(t, record, true)
	assertRevision := func(t *testing.T) {
		t.Helper()
		assertCleanupDB(t, f, "successful intake changed more than the one history revision",
			`SELECT c.chat_moderation_revision=$2 AND c.visibility='listed' AND c.status='open' AND c.deletion_requested_at IS NULL
			AND (SELECT last_value=2 AND is_called FROM public.demo_erasure_chat_order)
			AND (SELECT count(*)=1 FROM public.deletion_jobs WHERE account_id=$3 AND id=$4)
			AND (SELECT count(*)=1 FROM public.privacy_journal_entries WHERE target_id=$3 AND kind='delete_account' AND id=$4)
			FROM public.cases c WHERE c.id=$1`, chat.item.ID, revision+1, target, record)
		if snapshot(t, chat.item.ID, true) != withoutRevision || snapshot(t, control.item.ID, false) != unrelated {
			t.Fatal("case intake altered other case fields, historical assignments or physical messages")
		}
		assertMessagePage(t, control.list(control.reporter, controlPoll))
		if recipientJournalFile(t, record, true) != file {
			t.Fatal("main durable journal record changed")
		}
	}
	assertRevision(t)
	f.api(http.MethodGet, "/me", nil, chat.assignee.access, "").want(t, http.StatusUnauthorized)
	wantError(t, chat.list(chat.reporter, oldPoll), 400, "VALIDATION_FAILED")
	assertMessagePage(t, chat.list(chat.reporter, ""), retained.ID)
	again := request(target, key)
	assertDeletionReceipt(t, again)
	if !bytes.Equal(first.body, again.body) {
		t.Fatal("same-key account replay changed receipt")
	}
	assertRevision(t)
	t.Log("historical chat revision preceded Identity mark; rollback preserved reporter cursor and retry invalidated it once")
}

func (f caseTestFixture) failChatRevisionJournal(t *testing.T, target, caseID string, revision int64) func() {
	t.Helper()
	f.caseDDL(t, "CREATE SEQUENCE public.demo_erasure_chat_order")
	f.caseDDL(t, "CREATE SEQUENCE public.demo_erasure_chat_late")
	t.Cleanup(func() { f.caseDDL(t, "DROP SEQUENCE public.demo_erasure_chat_order, public.demo_erasure_chat_late") })
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_erasure_chat_order() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.id='%s' AND NEW.status='deletion_pending' THEN
			IF NOT EXISTS(SELECT 1 FROM public.cases WHERE id='%s' AND chat_moderation_revision=%d AND deletion_requested_at IS NULL AND visibility='listed')
				OR OLD.status<>'active' THEN
				RAISE EXCEPTION 'DEMO message revision did not precede account marking';
			END IF;
			PERFORM nextval('public.demo_erasure_chat_order');
		END IF;
		RETURN NEW;
	END
	$$`, target, caseID, revision+1))
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_erasure_chat_order()") })
	f.caseDDL(t, `CREATE TRIGGER demo_erasure_chat_order BEFORE UPDATE OF status ON public.identity_accounts
		FOR EACH ROW EXECUTE FUNCTION public.demo_erasure_chat_order()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_erasure_chat_order ON public.identity_accounts") })
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_erasure_chat_late() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.target_id='%s' AND NEW.kind='delete_account'
			AND EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=NEW.target_id AND status='deletion_pending')
			AND EXISTS(SELECT 1 FROM public.cases WHERE id='%s' AND chat_moderation_revision=%d AND deletion_requested_at IS NULL)
			AND EXISTS(SELECT 1 FROM public.staff_directory_requests WHERE operation='delete_account' AND result_id=NEW.target_id)
		THEN
			PERFORM nextval('public.demo_erasure_chat_late');
			RAISE EXCEPTION 'DEMO late journal failure after the historical chat mark';
		END IF;
		RETURN NEW;
	END
	$$`, target, caseID, revision+1))
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_erasure_chat_late()") })
	f.caseDDL(t, `CREATE TRIGGER demo_erasure_chat_late BEFORE INSERT ON public.privacy_journal_entries
		FOR EACH ROW EXECUTE FUNCTION public.demo_erasure_chat_late()`)
	remove := func() {
		f.caseDDL(t, "DROP TRIGGER IF EXISTS demo_erasure_chat_late ON public.privacy_journal_entries")
	}
	t.Cleanup(remove)
	return remove
}
