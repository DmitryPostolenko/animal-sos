package integration

import (
	"net/http"
	"os"
	"testing"
	"time"
)

type deliverySnapshot struct {
	ObservedAt     time.Time `json:"observed_at"`
	DueJobs        int       `json:"due_jobs"`
	OverdueSeconds int64     `json:"oldest_overdue_seconds"`
	WarningJobs    int       `json:"warning_jobs"`
	WarningSeconds int       `json:"warning_seconds"`
	Warning        bool      `json:"warning"`
}

func (f responderTestFixture) checkBacklog(t *testing.T, staff staffCredentials, query string, jobs int, warning bool) deliverySnapshot {
	t.Helper()
	r := f.admin.staff(http.MethodGet, "/operations"+query, nil, staff, "")
	assertCaseNoStore(t, r)
	s := decode[struct {
		Backlog deliverySnapshot `json:"notification_backlog"`
	}](t, r, http.StatusOK).Backlog
	if s.ObservedAt.IsZero() || s.WarningJobs != 20 || s.WarningSeconds != 60 || s.DueJobs != jobs ||
		s.Warning != warning || s.OverdueSeconds < 0 || (jobs == 0 && s.OverdueSeconds != 0) {
		t.Fatalf("unexpected scoped notification snapshot: %+v", s)
	}
	return s
}

func testStaffPushRequeue(t *testing.T) {
	base := newCaseTestFixture(t, true)
	f := responderTestFixture{caseTestFixture: base, admin: staffAuthFixture{fixture: base.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN")}}
	email, id := f.admin.staffAccount(t)
	f.grantResponderReviewer(t, id)
	staff, factor, _ := f.admin.enrollStaff(t, email, id)
	f.admin.regionalStepUp(t, staff, factor)
	chat, recipient := f.assignedPushChat(t)
	binding := f.bindPushDevice(t, recipient, "DEMO-operator-"+newID(t))
	newJob := func() string {
		return f.pushJob(t, chat.queueChatPush(t), binding)
	}
	markFailed := func(job string) {
		f.exec(t, `UPDATE public.outbound_push_jobs SET status='failed', attempts=5,
			lease_token=NULL, lease_until=NULL, last_error_code='TRANSIENT' WHERE id=$1`, job)
	}
	requeue := func(job string) response {
		return f.admin.staff(http.MethodPost, "/jobs/"+job+"/requeue",
			map[string]string{"reason": "DEMO check transient failure"}, staff, newID(t))
	}
	assertDenied := func(job string) {
		t.Helper()
		wantError(t, requeue(job), http.StatusConflict, "JOB_NOT_RETRYABLE")
		f.assertPushJob(t, job, "failed", "TRANSIENT")
	}
	job := newJob()
	// Neither a future ready job nor a retry in backoff is due. Earlier
	// dispatch work and the already-completed message are not deliveries due.
	f.exec(t, `UPDATE public.outbox_jobs j SET available_at = statement_timestamp() + interval '1 hour'
		FROM public.case_events e WHERE e.id=j.event_id AND e.case_id=$1 AND j.kind='case_assigned'`, chat.item.ID)
	f.exec(t, `UPDATE public.outbound_push_jobs SET attempts=1, available_at=statement_timestamp()+interval '1 hour' WHERE id=$1`, job)
	f.checkBacklog(t, staff, "", 0, false)
	f.exec(t, `UPDATE public.outbound_push_jobs SET status='leased', available_at=statement_timestamp()-interval '1 day',
		lease_token=gen_random_uuid(), lease_until=statement_timestamp()+interval '1 minute' WHERE id=$1`, job)
	f.checkBacklog(t, staff, "", 0, false)

	var expiredLease time.Time
	if err := f.db.QueryRow(f.ctx, `UPDATE public.outbound_push_jobs SET status='leased', attempts=1,
		lease_token=gen_random_uuid(), lease_until=statement_timestamp()-interval '1 minute' WHERE id=$1 RETURNING lease_until`, job).Scan(&expiredLease); err != nil {
		t.Fatal("could not prepare expired push lease")
	}
	page := decode[regionalPage[caseObject]](t, f.admin.staff(http.MethodGet, "/jobs?kind=notification_delivery&state=retrying", nil, staff, ""), 200)
	if len(page.Items) != 1 || caseString(page.Items[0], "id") != job || caseString(page.Items[0], "last_safe_error") != "LEASE_EXPIRED" {
		t.Fatal("the expired push lease is not visible as retrying in the staff queue")
	}
	dueAt, err := time.Parse(time.RFC3339Nano, caseString(page.Items[0], "due_at"))
	if err != nil || !dueAt.Equal(expiredLease) {
		t.Fatal("the retry queue did not show the expired lease deadline")
	}
	snapshot := f.checkBacklog(t, staff, "?region_id="+f.regionID, 1, true)
	if snapshot.OverdueSeconds != int64(snapshot.ObservedAt.Sub(expiredLease)/time.Second) {
		t.Fatal("the oldest overdue age did not use the lease deadline and statement clock")
	}
	probes := pilotFailureFixture{base}
	probes.assertLive(t, pilotAPI)
	probes.assertReadiness(t, pilotAPI, "ready", "ready")
	wantError(t, requeue(job), http.StatusConflict, "JOB_NOT_RETRYABLE")

	markFailed(job)
	f.checkBacklog(t, staff, "", 0, false)
	var expires time.Time
	if err := f.db.QueryRow(f.ctx, "SELECT expires_at FROM public.outbound_push_jobs WHERE id=$1", job).Scan(&expires); err != nil {
		t.Fatal("could not read original expiry")
	}
	summary := decode[caseObject](t, requeue(job), http.StatusOK)
	if caseString(summary, "id") != job || caseString(summary, "state") != "ready" {
		t.Fatal("retry did not return the original ready push job")
	}
	var retained bool
	if err := f.db.QueryRow(f.ctx, `SELECT expires_at=$2 AND device_binding_id=$3 AND attempts=0
		FROM public.outbound_push_jobs WHERE id=$1`, job, expires, binding).Scan(&retained); err != nil || !retained {
		t.Fatal("retry changed the original expiry, binding or retry budget")
	}
	f.checkBacklog(t, staff, "", 1, false)

	// The worker is paused. Exercise the depth threshold with due outbox
	// retries and the single requeued push; remove only this DEMO batch.
	prefix := "DEMO-backlog:" + newID(t) + ":"
	f.exec(t, `INSERT INTO public.outbox_jobs (event_id, kind, dedup_key, attempts, available_at)
		SELECT e.id, 'case_assigned', $2::text || n, 1, statement_timestamp()
		FROM public.case_events e CROSS JOIN generate_series(1, 19) n WHERE e.case_id=$1 AND e.type='assigned'`, chat.item.ID, prefix)
	f.checkBacklog(t, staff, "", 20, true)
	f.exec(t, "DELETE FROM public.outbox_jobs WHERE starts_with(dedup_key, $1)", prefix)

	expired := newJob()
	markFailed(expired)
	f.exec(t, "UPDATE public.outbound_push_jobs SET expires_at=statement_timestamp()-interval '1 second' WHERE id=$1", expired)
	assertDenied(expired)
	rotated := newJob()
	markFailed(rotated)
	f.bindPushDevice(t, recipient, "DEMO-operator-rotated-"+newID(t))
	assertDenied(rotated)
	revoked := newJob()
	markFailed(revoked)
	assertBlockResult(t, chat.block(chat.reporter, chat.assignee.id, newID(t)), "open", chat.item.ID)
	assertDenied(revoked)
}
