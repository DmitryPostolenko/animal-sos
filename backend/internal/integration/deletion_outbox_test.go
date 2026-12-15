package integration

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type deletionJobs struct{ held, pending, failed, done, superseded, other string }

func (chat caseMessageFixture) testDeletionJobRetirement(t *testing.T, recipient pushActor, request func() response) {
	t.Helper()
	token := "DEMO-erasure-push-" + newID(t)
	binding := chat.bindPushDevice(t, recipient, token)
	done := chat.queueMessageNotice(t, chat.reporter)
	chat.deliverNotice(t, done)
	notice := chat.noticeID(t, done, recipient.id)
	held := chat.queueMessageNotice(t, chat.reporter)
	lease := chat.claimNotice(t, held)
	pending := chat.queueMessageNotice(t, chat.assignee)
	failed := chat.queueMessageNotice(t, chat.reporter)
	already := chat.queueMessageNotice(t, chat.assignee)
	other := chat.assignedChat(t)
	otherNotice := other.queueChatPush(t)
	otherJob := other.queueMessageNotice(t, other.reporter)
	push := chat.watchErasurePush(t, recipient, token, binding, notice, otherNotice)
	photo := chat.seedErasurePhoto(t, "ready")
	deleted := chat.seedErasurePhoto(t, "deleted")
	otherPhoto := other.seedErasurePhoto(t, "ready")
	photoBefore, deletedBefore, otherPhotoBefore := photo.snapshot(t, chat), deleted.snapshot(t, chat), otherPhoto.snapshot(t, other)
	photo.witnessBeforeInbox(t, chat, notice)
	chat.exec(t, `UPDATE public.outbox_jobs SET status='failed',attempts=5,last_error_code='ATTEMPTS_EXHAUSTED' WHERE id=$1`, failed)
	chat.exec(t, `UPDATE public.outbox_jobs SET status='superseded',last_error_code='DEMO_ALREADY_RETIRED' WHERE id=$1`, already)
	jobs := deletionJobs{held, pending, failed, done, already, otherJob}

	var originalGeneration int
	if err := chat.db.QueryRow(chat.ctx, "SELECT dispatch_generation FROM public.cases WHERE id=$1",
		chat.item.ID).Scan(&originalGeneration); err != nil {
		t.Fatal("could not inspect the original dispatch generation")
	}
	reviewGeneration := originalGeneration + 1
	before := chat.deletionCaseSnapshot(t)
	doneBefore := chat.deletionJobSnapshot(t, done)
	alreadyBefore := chat.deletionJobSnapshot(t, already)
	otherBefore := chat.deletionJobSnapshot(t, otherJob)
	journalBefore := countDeletionFiles(t)
	removeFault := chat.failBeforeDeletionJournal(t, jobs, reviewGeneration, push.ids)
	request().want(t, http.StatusServiceUnavailable)
	assertCleanupDB(t, chat.caseTestFixture, "failure did not reach the fenced private journal insert",
		`SELECT last_value=1 AND is_called FROM public.demo_erasure_boundary_witness`)
	if got := chat.deletionCaseSnapshot(t); got != before {
		t.Fatal("failed journal INSERT did not restore the original full case, assignment, outbox lease, inbox, tasks and request records")
	}
	if chat.deletionJobSnapshot(t, otherJob) != otherBefore {
		t.Fatal("failed intake changed an unrelated job")
	}
	if countDeletionFiles(t) != journalBefore {
		t.Fatal("failed journal INSERT produced a durable journal file")
	}
	push.assertRollback(t)
	assertIntakeMediaOrder(t, chat, 1)
	if photo.snapshot(t, chat) != photoBefore || deleted.snapshot(t, chat) != deletedBefore || otherPhoto.snapshot(t, other) != otherPhotoBefore {
		t.Fatal("late journal failure changed the original ready, retired or unrelated photo/object rows")
	}

	removeFault()
	var beforeRetry time.Time
	if err := chat.db.QueryRow(chat.ctx, "SELECT clock_timestamp()").Scan(&beforeRetry); err != nil {
		t.Fatal("could not anchor the retry to the database clock")
	}
	request().want(t, http.StatusNoContent)
	assertCleanupDB(t, chat.caseTestFixture, "retry did not insert one open review for the current case generation and region",
		`SELECT count(*)=1 AND bool_and(t.region_id=c.region_id AND t.dispatch_generation=$2
			AND t.dispatch_generation=c.dispatch_generation AND t.activity_version=0
			AND t.resolved_at IS NULL AND t.due_at >= $3 AND t.due_at <= clock_timestamp())
		FROM public.operator_tasks t JOIN public.cases c ON c.id=t.case_id
		WHERE t.case_id=$1 AND t.kind='account_deletion_review'`, chat.item.ID, reviewGeneration, beforeRetry)
	assertCleanupDB(t, chat.caseTestFixture, "intake did not retire only live jobs and persist one request",
		`SELECT (SELECT count(*)=3 AND bool_and(status='superseded' AND lease_token IS NULL AND lease_until IS NULL
			AND last_error_code='GRANT_OR_EVENT_STALE') FROM public.outbox_jobs WHERE id IN ($2,$3,$4))
		AND (SELECT attempts=1 FROM public.outbox_jobs WHERE id=$2)
		AND (SELECT attempts=5 FROM public.outbox_jobs WHERE id=$4)
		AND NOT EXISTS(SELECT 1 FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id
			WHERE e.case_id=$1 AND j.status IN ('pending','leased','failed'))
		AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE case_id=$1)
		AND (SELECT count(*)=1 FROM public.deletion_jobs WHERE case_id=$1)
		AND (SELECT count(*)=1 FROM public.privacy_journal_entries WHERE kind='delete_case' AND target_id=$1)
		AND (SELECT count(*)=1 FROM public.staff_directory_requests WHERE operation='delete_case' AND result_id=$1)
		AND (SELECT count(*)=1 FROM public.staff_audit_events WHERE action='request_deletion' AND target_type='case' AND target_id=$1)`,
		chat.item.ID, held, pending, failed)
	if chat.deletionJobSnapshot(t, done) != doneBefore || chat.deletionJobSnapshot(t, already) != alreadyBefore ||
		chat.deletionJobSnapshot(t, otherJob) != otherBefore {
		t.Fatal("intake changed a completed, already superseded or unrelated job")
	}
	verifyCommittedDeletionFile(t, chat, journalBefore)
	push.assertGone(t)
	push.finishStale(t)
	assertIntakeMediaOrder(t, chat, 2)
	if deleted.snapshot(t, chat) != deletedBefore || otherPhoto.snapshot(t, other) != otherPhotoBefore {
		t.Fatal("case intake rewrote an already deleted photo or another case's ready photo")
	}
	assertCleanupDB(t, chat.caseTestFixture, "retry did not retain the three tracked private objects",
		"SELECT count(*)=3 FROM public.deletion_job_objects o JOIN public.deletion_jobs j ON j.id=o.job_id WHERE j.case_id=$1 AND o.object_key IN ($2,$3,$4)",
		chat.item.ID, photo.source, photo.full, photo.preview)
	photoCommitted := photo.snapshot(t, chat)

	committed := chat.deletionCaseSnapshot(t)
	chat.processNotice(t, lease)
	request().want(t, http.StatusNoContent)
	if chat.deletionCaseSnapshot(t) != committed {
		t.Fatal("the spent lease or replay changed committed intake effects")
	}
	verifyCommittedDeletionFile(t, chat, journalBefore)
	push.assertGone(t)
	assertIntakeMediaOrder(t, chat, 2)
	if photo.snapshot(t, chat) != photoCommitted || deleted.snapshot(t, chat) != deletedBefore || otherPhoto.snapshot(t, other) != otherPhotoBefore {
		t.Fatal("replay changed committed or unrelated photo rows")
	}
	t.Log("ready media fenced before inbox and rolled back before durable journal")
	if os.Getenv("ASOS_TEST_JOURNAL_DIR") != "" {
		t.Log("read-only journal witness: no record on rollback; one matching record on success and replay")
	}
}

func countDeletionFiles(t *testing.T) int {
	t.Helper()
	dir := os.Getenv("ASOS_TEST_JOURNAL_DIR")
	if dir == "" {
		return 0 // file assertion is enabled by the dedicated scratch stack
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal("could not inspect the disposable journal")
	}
	var count int
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".record" {
			count++
		}
	}
	return count
}

func verifyCommittedDeletionFile(t *testing.T, chat caseMessageFixture, before int) {
	t.Helper()
	dir := os.Getenv("ASOS_TEST_JOURNAL_DIR")
	if dir == "" {
		return
	}
	var job string
	if err := chat.db.QueryRow(chat.ctx, "SELECT id FROM public.deletion_jobs WHERE case_id=$1", chat.item.ID).Scan(&job); err != nil {
		t.Fatal("committed deletion job is missing")
	}
	info, err := os.Stat(filepath.Join(dir, job+".record"))
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 16 || countDeletionFiles(t) != before+1 {
		t.Fatal("intake did not leave exactly one durable journal file matching the committed deletion job")
	}
}

func (chat caseMessageFixture) deletionJobSnapshot(t *testing.T, id string) string {
	t.Helper()
	var snapshot string
	if err := chat.db.QueryRow(chat.ctx, "SELECT to_jsonb(j)::text FROM public.outbox_jobs j WHERE id=$1", id).Scan(&snapshot); err != nil {
		t.Fatal("could not inspect the isolated deletion job snapshot")
	}
	return snapshot
}

func (chat caseMessageFixture) deletionCaseSnapshot(t *testing.T) string {
	t.Helper()
	var snapshot string
	err := chat.db.QueryRow(chat.ctx, `SELECT jsonb_build_array(
		to_jsonb(c),
		(SELECT jsonb_agg(a ORDER BY a.id) FROM public.case_assignments a WHERE a.case_id=c.id),
		(SELECT jsonb_agg(e ORDER BY e.id) FROM public.case_events e WHERE e.case_id=c.id),
		(SELECT jsonb_agg(j ORDER BY j.id) FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id WHERE e.case_id=c.id),
		(SELECT jsonb_agg(n ORDER BY n.id) FROM public.in_app_notifications n WHERE n.case_id=c.id),
		(SELECT jsonb_agg(t ORDER BY t.id) FROM public.operator_tasks t WHERE t.case_id=c.id),
		(SELECT jsonb_agg(j ORDER BY j.id) FROM public.deletion_jobs j WHERE j.case_id=c.id),
		(SELECT jsonb_agg(r ORDER BY r.id) FROM public.privacy_journal_entries r WHERE r.kind='delete_case' AND r.target_id=c.id),
		(SELECT count(*) FROM public.staff_directory_requests s WHERE s.result_id=c.id AND s.operation='delete_case'),
		(SELECT count(*) FROM public.staff_audit_events a WHERE a.target_id=c.id AND a.target_type='case' AND a.action='request_deletion')
		)::text FROM public.cases c WHERE c.id=$1`, chat.item.ID).Scan(&snapshot)
	if err != nil {
		t.Fatalf("could not inspect the isolated case deletion snapshot: %v", err)
	}
	return snapshot
}

func (chat caseMessageFixture) failBeforeDeletionJournal(t *testing.T, jobs deletionJobs, generation int, push erasurePushIDs) func() {
	t.Helper()
	chat.caseDDL(t, "CREATE SEQUENCE public.demo_erasure_boundary_witness")
	t.Cleanup(func() { chat.caseDDL(t, "DROP SEQUENCE public.demo_erasure_boundary_witness") })
	// Only the exact synthetic case, after all three real status changes and
	// prior Staff writes, can reach the non-transactional witness.
	chat.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_fail_deletion_journal() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.kind='delete_case' AND NEW.target_id='%s'
			AND (SELECT count(*)=3 AND bool_and(j.status='superseded'
				AND j.lease_token IS NULL AND j.lease_until IS NULL AND j.last_error_code='GRANT_OR_EVENT_STALE')
				FROM public.outbox_jobs j WHERE j.id IN ('%s','%s','%s'))
			AND (SELECT status='done' FROM public.outbox_jobs WHERE id='%s')
			AND (SELECT status='superseded' FROM public.outbox_jobs WHERE id='%s')
			AND (SELECT status='pending' FROM public.outbox_jobs WHERE id='%s')
			AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE case_id=NEW.target_id)
			AND EXISTS(SELECT 1 FROM public.cases c JOIN public.deletion_jobs j ON j.case_id=c.id
				WHERE c.id=NEW.target_id AND j.id=NEW.job_id AND c.visibility='hidden' AND c.moderation_state='hidden'
					AND c.deletion_requested_at=j.requested_at AND c.updated_at=j.requested_at)
			AND EXISTS(SELECT 1 FROM public.case_assignments WHERE case_id=NEW.target_id AND ended_at IS NOT NULL)
			AND (SELECT count(*)=1 AND bool_and(t.region_id=c.region_id AND t.dispatch_generation=%d
				AND t.dispatch_generation=c.dispatch_generation AND t.activity_version=0
				AND t.due_at IS NOT NULL AND t.resolved_at IS NULL)
				FROM public.operator_tasks t JOIN public.cases c ON c.id=t.case_id
				WHERE t.case_id=NEW.target_id AND t.kind='account_deletion_review')
			AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id='%s')
			AND NOT EXISTS(SELECT 1 FROM public.outbound_push_jobs WHERE id='%s')
			AND EXISTS(SELECT 1 FROM public.push_devices WHERE id='%s' AND disabled_at IS NULL AND token_cipher IS NOT NULL)
			AND EXISTS(SELECT 1 FROM public.outbound_push_jobs p JOIN public.in_app_notifications n ON n.id=p.notification_id
				WHERE p.id='%s' AND n.id='%s' AND n.case_id IS NULL)
			AND EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id='%s' AND case_id<>NEW.target_id)
			AND EXISTS(SELECT 1 FROM public.deletion_jobs WHERE id=NEW.job_id AND case_id=NEW.target_id)
			AND EXISTS(SELECT 1 FROM public.staff_directory_requests q JOIN public.staff_audit_events a ON a.actor_id=q.actor_id
				WHERE q.operation='delete_case' AND q.result_id=NEW.target_id
				AND a.action='request_deletion' AND a.target_type='case' AND a.target_id=NEW.target_id)
		THEN
			PERFORM nextval('public.demo_erasure_boundary_witness');
			RAISE EXCEPTION 'DEMO late deletion journal insert failure';
		END IF;
		RETURN NEW;
	END;
	$$`, chat.item.ID, jobs.held, jobs.pending, jobs.failed, jobs.done, jobs.superseded, jobs.other, generation,
		push.notice, push.job, push.binding, push.caselessJob, push.caseless, push.other))
	t.Cleanup(func() { chat.caseDDL(t, "DROP FUNCTION public.demo_fail_deletion_journal()") })
	chat.caseDDL(t, `CREATE TRIGGER demo_fail_deletion_journal BEFORE INSERT ON public.privacy_journal_entries
		FOR EACH ROW EXECUTE FUNCTION public.demo_fail_deletion_journal()`)
	remove := func() {
		chat.caseDDL(t, "DROP TRIGGER IF EXISTS demo_fail_deletion_journal ON public.privacy_journal_entries")
	}
	t.Cleanup(remove)
	return remove
}
