package integration

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type recipientErasureChat struct {
	caseMessageFixture
	reporterPush, recipient pushActor
}

func (f caseTestFixture) assignedRecipientErasureChat(t *testing.T) recipientErasureChat {
	t.Helper()
	reporter := f.signInPushActor(t, demoEmail(t), newID(t))
	rec := f.signInPushActor(t, demoEmail(t), newID(t))
	body := f.publication(t)
	item := f.assertPublished(t, f.createCase(body, reporter.access, newID(t)), reporter.id, body)
	f.seedApprovedAssignmentResponder(t, rec.id, body.Location)
	path := "/cases/" + item.ID
	assignment := assertPrivateAssignmentResponse(t, f.assignmentCommand(path+"/claim", nil, rec.access, newID(t), 1),
		item, rec.id, 2)
	return recipientErasureChat{caseMessageFixture: caseMessageFixture{
		caseTestFixture: f, item: item, publication: body, path: path, assignment: assignment,
		reporter: reporter.responderActor, assignee: rec.responderActor,
	}, reporterPush: reporter, recipient: rec}
}

type recipientErasureRows struct {
	binding, family, mainRecord           string
	caseNotice, caseJob                   string
	caseless, caselessJob                 string
	reporter, reporterJob, reporterDevice string
	revision                              int64
}

func (chat recipientErasureChat) testRecipientInboxErasure(t *testing.T, staff staffAuthFixture, request func() response) {
	t.Helper()
	token := "DEMO-account-erasure-" + newID(t)
	rows := recipientErasureRows{
		binding:        chat.bindPushDevice(t, chat.recipient, token),
		reporterDevice: chat.bindPushDevice(t, chat.reporterPush, "DEMO-reporter-kept-"+newID(t)),
		mainRecord:     recipientMainJournalID(chat.recipient.id),
	}
	original := chat.pushBinding(t, rows.binding)
	rows.family, rows.revision = original.family, original.revision
	assertSealedPushToken(t, original, token)
	grants := chat.newRecipientGrantFixture(t, staff)
	assertStaffActive := func(t *testing.T) {
		t.Helper()
		view := decode[staffSessionView](t, staff.staff(http.MethodGet, "/me", nil, grants.credentials, ""), http.StatusOK)
		if view.UserID != chat.recipient.id || len(view.Roles) != 2 {
			t.Fatal("the original staff session no longer sees both live grants")
		}
	}
	assertStaffActive(t)

	rows.caseNotice = chat.queueChatPush(t)
	rows.caseJob = chat.pushJob(t, rows.caseNotice, rows.binding)
	rows.caseless = newID(t)
	chat.exec(t, `INSERT INTO public.in_app_notifications(id,event_id,recipient_id,type)
		VALUES($1,gen_random_uuid(),$2,'responder_verification_decided')`, rows.caseless, chat.recipient.id)
	rows.caselessJob = chat.pushJob(t, rows.caseless, rows.binding)
	caseOutbox := chat.queueMessageNotice(t, chat.assignee)
	chat.deliverNotice(t, caseOutbox)
	rows.reporter = chat.noticeID(t, caseOutbox, chat.reporter.id)
	rows.reporterJob = chat.pushJob(t, rows.reporter, rows.reporterDevice)
	assertCleanupDB(t, chat.caseTestFixture, "missing two recipient inbox rows or same-case reporter control",
		`SELECT NOT EXISTS(SELECT 1 FROM public.cases WHERE author_id=$1)
		AND EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$2 AND recipient_id=$1 AND case_id=$4)
		AND EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$3 AND recipient_id=$1 AND case_id IS NULL)
		AND EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$5 AND recipient_id=$6 AND case_id=$4)`,
		chat.recipient.id, rows.caseNotice, rows.caseless, chat.item.ID, rows.reporter, chat.reporter.id)

	chat.exec(t, "UPDATE public.outbound_push_jobs SET available_at=TIMESTAMPTZ '2000-01-01 00:00:00+00' WHERE id=$1", rows.caseJob)
	codec, err := notifications.NewDeviceTokenCodec([32]byte{1})
	if err != nil {
		t.Fatal("could not initialize the synthetic push fixture")
	}
	decrypt := os.Getenv("PUSH_DEVICE_KEY_FILE") != ""
	if decrypt {
		codec = integrationDeviceCodec(t)
	}
	queue := notifications.Push(chat.db, codec, nil).Queue
	lease, err := queue.ClaimPush(chat.ctx, 5, 30)
	if err != nil || lease == nil || lease.ID.String() != rows.caseJob || lease.Status != "leased" || lease.Attempts != 1 || !lease.Token.Valid {
		t.Fatal("push queue did not claim the account's real case delivery")
	}
	assertTarget := func(t *testing.T) {
		t.Helper()
		target, err := queue.Target(chat.ctx, *lease)
		if err != nil || target == nil || target.Notice.String() != rows.caseNotice || target.Case.String() != chat.item.ID ||
			target.Account.String() != chat.recipient.id || target.Device.String() != chat.recipient.device ||
			target.Type != "case_message_received" || target.Locale != "en" || !bytes.Equal(target.Cipher, original.cipher) {
			t.Fatal("the original target lease lost its case, account, device or encrypted token")
		}
		if decrypt {
			plain, err := codec.Open(target.Account, target.Device, target.Cipher)
			if err != nil || plain != token {
				t.Fatal("the original synthetic token was not restored")
			}
		}
	}
	assertTarget(t)
	before := chat.recipientIntakeSnapshot(t, rows)
	grantBefore := grants.snapshot(t, chat)
	assertControls := grants.controls(t, chat)
	grants.witnessOrder(t, chat, rows)
	assertReporter := chat.reporterInboxControl(t, rows)
	recipientJournalFile(t, rows.mainRecord, false)
	removeFault := chat.failBeforeRecipientJournal(t, rows, grants)
	request().want(t, http.StatusServiceUnavailable)
	assertCleanupDB(t, chat.caseTestFixture, "fault did not reach the two physical cascades before the main journal insert",
		"SELECT last_value=1 AND is_called FROM public.demo_recipient_intake_witness")
	grants.assertUpdateCount(t, chat, 2)
	if grants.snapshot(t, chat) != grantBefore {
		t.Fatal("failed intake changed grant rows, their journal entries or the staff session")
	}
	assertControls(t)
	assertStaffActive(t)
	if chat.recipientIntakeSnapshot(t, rows) != before {
		t.Fatal("failed intake changed the account, family, binding, assignment, inbox, leases or request receipt")
	}
	assertReporter(t)
	recipientJournalFile(t, rows.mainRecord, false)
	assertTarget(t)
	chat.api(http.MethodGet, "/me", nil, chat.recipient.access, "").want(t, http.StatusOK)
	if decrypt {
		t.Log("recipient rollback restored the original push lease, decryptable token and authenticated session")
	}

	removeFault()
	var retryStarted time.Time
	if err := chat.db.QueryRow(chat.ctx, "SELECT clock_timestamp()").Scan(&retryStarted); err != nil {
		t.Fatal("could not anchor grant retirement to the database clock")
	}
	first := request()
	assertDeletionReceipt(t, first)
	persisted := decode[struct{ ID string }](t, first, http.StatusAccepted)
	if persisted.ID != rows.mainRecord {
		t.Fatal("authorized intake did not return the expected durable account record")
	}
	recordFile := recipientJournalFile(t, rows.mainRecord, true)
	grants.assertUpdateCount(t, chat, 4)
	grants.assertRevoked(t, chat, retryStarted)
	assertControls(t)
	wantError(t, staff.staff(http.MethodGet, "/me", nil, grants.credentials, ""), 401, "AUTH_REQUIRED")
	grantCommitted := grants.snapshot(t, chat)
	assertCommitted := func(t *testing.T) {
		t.Helper()
		assertCleanupDB(t, chat.caseTestFixture, "intake did not physically remove both target inbox/push pairs and disable the binding once",
			`SELECT NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE recipient_id=$1 OR id IN ($2,$3))
			AND NOT EXISTS(SELECT 1 FROM public.outbound_push_jobs WHERE id IN ($4,$5))
			AND EXISTS(SELECT 1 FROM public.push_devices WHERE id=$6 AND disabled_at IS NOT NULL
				AND token_cipher IS NULL AND token_digest IS NULL AND revision=$7)
			AND (SELECT count(*)=1 FROM public.privacy_journal_entries WHERE id=$8 AND target_id=$1 AND kind='delete_account')
			AND (SELECT count(*)=1 FROM public.deletion_jobs WHERE id=$8 AND account_id=$1)
			AND (SELECT count(*)=1 FROM public.staff_directory_requests WHERE operation='delete_account' AND result_id=$1)
			AND (SELECT count(*)=1 FROM public.staff_audit_events WHERE action='request_deletion' AND target_type='user' AND target_id=$1)`,
			chat.recipient.id, rows.caseNotice, rows.caseless, rows.caseJob, rows.caselessJob, rows.binding, rows.revision+1, rows.mainRecord)
		assertReporter(t)
		if recipientJournalFile(t, rows.mainRecord, true) != recordFile {
			t.Fatal("the main durable journal record changed")
		}
	}
	assertCommitted(t)
	if target, err := queue.Target(chat.ctx, *lease); err != nil || target != nil {
		t.Fatal("committed intake left a current push target")
	}
	if err := queue.CompletePush(chat.ctx, *lease, "failed", "UNREGISTERED", 0); err != nil {
		t.Fatal("stale completion returned an error")
	}
	second := request()
	assertDeletionReceipt(t, second)
	if !bytes.Equal(second.body, first.body) {
		t.Fatal("account deletion replay changed the receipt")
	}
	assertCommitted(t)
	grants.assertUpdateCount(t, chat, 4)
	if grants.snapshot(t, chat) != grantCommitted {
		t.Fatal("same-key replay changed physical grant, journal or staff-session rows")
	}
	assertControls(t)
	t.Log("grant ordering, per-grant journal rollback and exactly-once retry verified")
}

func (chat recipientErasureChat) recipientIntakeSnapshot(t *testing.T, rows recipientErasureRows) string {
	t.Helper()
	return chat.erasurePushSnapshot(t, `SELECT jsonb_build_array(
		(SELECT to_jsonb(a) FROM public.identity_accounts a WHERE id=$1),
		(SELECT to_jsonb(f) FROM public.identity_families f WHERE id=$2),
		(SELECT to_jsonb(d) FROM public.push_devices d WHERE id=$3),
		(SELECT to_jsonb(c) FROM public.cases c WHERE id=$4),
		(SELECT to_jsonb(a) FROM public.case_assignments a WHERE id=$5),
		(SELECT jsonb_agg(e ORDER BY e.id) FROM public.case_events e WHERE e.case_id=$4),
		(SELECT jsonb_agg(t ORDER BY t.id) FROM public.operator_tasks t WHERE t.case_id=$4),
		(SELECT jsonb_agg(n ORDER BY n.id) FROM public.in_app_notifications n WHERE n.recipient_id=$1),
		(SELECT jsonb_agg(j ORDER BY j.id) FROM public.outbound_push_jobs j WHERE j.device_binding_id=$3),
		(SELECT jsonb_agg(j ORDER BY j.id) FROM public.deletion_jobs j WHERE j.account_id=$1),
		(SELECT to_jsonb(r) FROM public.privacy_journal_entries r WHERE r.id=$6),
		(SELECT count(*) FROM public.staff_directory_requests WHERE operation='delete_account' AND result_id=$1),
		(SELECT count(*) FROM public.staff_audit_events WHERE action='request_deletion' AND target_type='user' AND target_id=$1)
		)::text`, chat.recipient.id, rows.family, rows.binding, chat.item.ID, chat.assignment, rows.mainRecord)
}

func (chat recipientErasureChat) reporterInboxControl(t *testing.T, rows recipientErasureRows) func(*testing.T) {
	t.Helper()
	snapshot := func(t *testing.T) string {
		t.Helper()
		return chat.erasurePushSnapshot(t, `SELECT jsonb_build_array(
			(SELECT to_jsonb(n) FROM public.in_app_notifications n WHERE id=$1),
			(SELECT to_jsonb(j) FROM public.outbound_push_jobs j WHERE id=$2),
			(SELECT to_jsonb(d) FROM public.push_devices d WHERE id=$3))::text`, rows.reporter, rows.reporterJob, rows.reporterDevice)
	}
	before := snapshot(t)
	return func(t *testing.T) {
		t.Helper()
		if snapshot(t) != before {
			t.Fatal("recipient intake changed the same-case reporter's physical inbox, push or device row")
		}
	}
}

func recipientMainJournalID(account string) string {
	digest := sha256.Sum256([]byte("animal-sos/deletion/v1/delete_account/" + account))
	id := value.ID{Valid: true}
	copy(id.Bytes[:], digest[:16])
	id.Bytes[6] = (id.Bytes[6] & 0x0f) | 0x80
	id.Bytes[8] = (id.Bytes[8] & 0x3f) | 0x80
	return id.String()
}

func recipientJournalFile(t *testing.T, id string, want bool) [32]byte {
	t.Helper()
	dir := os.Getenv("ASOS_TEST_JOURNAL_DIR")
	if dir == "" {
		return [32]byte{}
	}
	data, err := os.ReadFile(filepath.Join(dir, id+".record"))
	if !want {
		if !os.IsNotExist(err) {
			t.Fatal("main journal record was present before a committed account request")
		}
		return [32]byte{}
	}
	if err != nil || len(data) <= 16 {
		t.Fatal("committed account request did not publish its main journal record")
	}
	return sha256.Sum256(data)
}

func (chat recipientErasureChat) failBeforeRecipientJournal(t *testing.T, rows recipientErasureRows, grants recipientGrantFixture) func() {
	t.Helper()
	chat.caseDDL(t, "CREATE SEQUENCE public.demo_recipient_intake_witness")
	t.Cleanup(func() { chat.caseDDL(t, "DROP SEQUENCE public.demo_recipient_intake_witness") })
	chat.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_fail_recipient_journal() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.kind='delete_account' AND NEW.target_id='%s' AND NEW.id='%s'
			AND EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=NEW.target_id AND status='deletion_pending')
			AND EXISTS(SELECT 1 FROM public.identity_families WHERE id='%s' AND revoked_at IS NOT NULL AND device_id IS NULL)
			AND EXISTS(SELECT 1 FROM public.push_devices WHERE id='%s' AND disabled_at IS NOT NULL
				AND token_cipher IS NULL AND token_digest IS NULL AND revision=%d)
			AND (SELECT count(*)=2 FROM public.staff_grants g JOIN public.privacy_journal_entries j
				ON j.kind='revoke_staff_grant' AND j.target_id=g.id AND j.recorded_at>=g.revoked_at
				WHERE g.id IN ('%s','%s') AND g.revoked_at IS NOT NULL)
			AND EXISTS(SELECT 1 FROM public.staff_sessions s JOIN public.privacy_journal_entries j
				ON j.kind='revoke_staff_session' AND j.target_id=s.id
				WHERE s.id='%s' AND s.revoked_at IS NOT NULL AND s.step_up_until IS NULL)
			AND NOT EXISTS(SELECT 1 FROM public.cases WHERE author_id=NEW.target_id)
			AND EXISTS(SELECT 1 FROM public.cases WHERE id='%s' AND status='open' AND visibility='listed'
				AND deletion_requested_at IS NULL)
			AND EXISTS(SELECT 1 FROM public.case_assignments WHERE id='%s' AND ended_at IS NOT NULL)
			AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE recipient_id=NEW.target_id)
			AND NOT EXISTS(SELECT 1 FROM public.outbound_push_jobs WHERE id IN ('%s','%s'))
			AND EXISTS(SELECT 1 FROM public.outbound_push_jobs p JOIN public.in_app_notifications n ON n.id=p.notification_id
				WHERE p.id='%s' AND n.id='%s')
			AND EXISTS(SELECT 1 FROM public.deletion_jobs WHERE id=NEW.job_id AND account_id=NEW.target_id)
			AND EXISTS(SELECT 1 FROM public.staff_directory_requests q JOIN public.staff_audit_events a ON a.actor_id=q.actor_id
				WHERE q.operation='delete_account' AND q.result_id=NEW.target_id
				AND a.action='request_deletion' AND a.target_type='user' AND a.target_id=NEW.target_id)
		THEN
			PERFORM nextval('public.demo_recipient_intake_witness');
			RAISE EXCEPTION 'DEMO late recipient erasure journal insert failure';
		END IF;
		RETURN NEW;
	END;
	$$`, chat.recipient.id, rows.mainRecord, rows.family, rows.binding, rows.revision+1, grants.first, grants.second, grants.session,
		chat.item.ID, chat.assignment, rows.caseJob, rows.caselessJob, rows.reporterJob, rows.reporter))
	t.Cleanup(func() { chat.caseDDL(t, "DROP FUNCTION public.demo_fail_recipient_journal()") })
	chat.caseDDL(t, `CREATE TRIGGER demo_fail_recipient_journal BEFORE INSERT ON public.privacy_journal_entries
		FOR EACH ROW EXECUTE FUNCTION public.demo_fail_recipient_journal()`)
	remove := func() {
		chat.caseDDL(t, "DROP TRIGGER IF EXISTS demo_fail_recipient_journal ON public.privacy_journal_entries")
	}
	t.Cleanup(remove)
	return remove
}
