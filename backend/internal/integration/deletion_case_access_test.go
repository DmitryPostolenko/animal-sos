package integration

import (
	"fmt"
	"net/http"
	"testing"
)

func (f caseTestFixture) testErasureMaxVersion(t *testing.T, request func(string, string, int) response) {
	t.Helper()
	const maxVersion = 9007199254740991
	reporter, access := f.reporter(t)
	body := f.publication(t)
	target := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body).ID
	peer, peerAccess := f.reporter(t)
	controlBody := f.publication(t)
	control := f.assertPublished(t, f.createCase(controlBody, peerAccess, newID(t)), peer, controlBody).ID
	if target == control {
		t.Fatal("control must be a distinct case")
	}
	f.exec(t, `UPDATE public.cases SET version=$2,
		deletion_requested_at=TIMESTAMPTZ '2001-01-01 00:00:00+00',
		updated_at=TIMESTAMPTZ '2002-01-01 00:00:00+00' WHERE id=$1`, target, int64(maxVersion))
	snapshot := func(t *testing.T, id string) string {
		t.Helper()
		return (caseMessageFixture{caseTestFixture: f}).erasurePushSnapshot(t, `SELECT jsonb_build_array(to_jsonb(c),c.xmin::text,
			(SELECT jsonb_agg(t ORDER BY t.id) FROM public.operator_tasks t WHERE t.case_id=c.id),
			(SELECT jsonb_agg(j ORDER BY j.id) FROM public.deletion_jobs j WHERE j.case_id=c.id),
			(SELECT count(*) FROM public.staff_directory_requests r WHERE r.operation='delete_case' AND r.result_id=c.id),
			(SELECT count(*) FROM public.staff_audit_events a WHERE a.action='request_deletion' AND a.target_id=c.id)
			)::text FROM public.cases c WHERE c.id=$1`, id)
	}
	original, untouched := snapshot(t, target), snapshot(t, control)
	removeFault := f.failCappedErasureJournal(t, target)
	files := countDeletionFiles(t)
	key := newID(t)
	request(target, key, maxVersion-1).want(t, http.StatusConflict)
	request(target, key, maxVersion).want(t, http.StatusServiceUnavailable)
	assertCleanupDB(t, f, "fault did not observe the real capped case mutation before the main journal",
		"SELECT last_value=1 AND is_called FROM public.demo_capped_erasure_witness")
	if snapshot(t, target) != original || snapshot(t, control) != untouched || countDeletionFiles(t) != files {
		t.Fatal("fault did not restore the original case rows, job/receipt or durable file count")
	}
	removeFault()
	request(target, key, maxVersion).want(t, http.StatusNoContent)
	assertCleanupDB(t, f, "capped hide reset the earlier marker, changed state or did not use the job timestamp",
		`SELECT c.version=9007199254740991 AND c.visibility='hidden' AND c.moderation_state='hidden'
		AND c.deletion_requested_at=TIMESTAMPTZ '2001-01-01 00:00:00+00'
		AND c.updated_at=j.requested_at AND c.updated_at>c.deletion_requested_at
		AND NOT EXISTS(SELECT 1 FROM public.case_assignments a WHERE a.case_id=c.id)
		AND (SELECT count(*)=1 FROM public.operator_tasks t WHERE t.case_id=c.id AND t.kind='account_deletion_review')
		AND (SELECT count(*)=1 FROM public.privacy_journal_entries r WHERE r.kind='delete_case' AND r.target_id=c.id AND r.recorded_at=j.requested_at)
		FROM public.cases c JOIN public.deletion_jobs j ON j.case_id=c.id WHERE c.id=$1`, target)
	verifyCommittedDeletionFile(t, caseMessageFixture{caseTestFixture: f, item: publishedCase{ID: target}}, files)
	committed := snapshot(t, target)
	request(target, key, maxVersion).want(t, http.StatusNoContent)
	if snapshot(t, target) != committed {
		t.Fatal("same-key replay changed the committed target state")
	}
	if snapshot(t, control) != untouched {
		t.Fatal("case intake changed another case")
	}
	verifyCommittedDeletionFile(t, caseMessageFixture{caseTestFixture: f, item: publishedCase{ID: target}}, files)
	t.Log("case hide retained old marker and capped version; failed intake rolled back and retry used exact job time")
}

func (f caseTestFixture) failCappedErasureJournal(t *testing.T, target string) func() {
	t.Helper()
	f.caseDDL(t, "CREATE SEQUENCE public.demo_capped_erasure_witness")
	t.Cleanup(func() { f.caseDDL(t, "DROP SEQUENCE public.demo_capped_erasure_witness") })
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_capped_erasure_fault() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.kind='delete_case' AND NEW.target_id='%s'
			AND EXISTS(SELECT 1 FROM public.cases c JOIN public.deletion_jobs j ON j.case_id=c.id
				WHERE c.id=NEW.target_id AND j.id=NEW.job_id AND c.deletion_requested_at=TIMESTAMPTZ '2001-01-01 00:00:00+00'
				AND c.version=9007199254740991 AND c.visibility='hidden' AND c.moderation_state='hidden'
				AND c.updated_at=j.requested_at AND c.updated_at=NEW.recorded_at
				AND EXISTS(SELECT 1 FROM public.operator_tasks t WHERE t.case_id=c.id AND t.kind='account_deletion_review'))
		THEN
			PERFORM nextval('public.demo_capped_erasure_witness');
			RAISE EXCEPTION 'DEMO late capped case journal failure';
		END IF;
		RETURN NEW;
	END
	$$`, target))
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_capped_erasure_fault()") })
	f.caseDDL(t, `CREATE TRIGGER demo_capped_erasure_fault BEFORE INSERT ON public.privacy_journal_entries
		FOR EACH ROW EXECUTE FUNCTION public.demo_capped_erasure_fault()`)
	remove := func() {
		f.caseDDL(t, "DROP TRIGGER IF EXISTS demo_capped_erasure_fault ON public.privacy_journal_entries")
	}
	t.Cleanup(remove)
	return remove
}
