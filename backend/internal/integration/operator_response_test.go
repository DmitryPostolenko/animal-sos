package integration

import (
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/jackc/pgx/v5"
)

func TestOperatorResponseIntegration(t *testing.T) {
	if os.Getenv("ASOS_OPERATOR_RESPONSE") != "1" {
		t.Skip("requires the isolated Compose admin, API, PostGIS and Mailpit with controlled worker delivery")
	}
	t.Run("immediate no candidates is a separate private signal", func(t *testing.T) {
		f := newCaseTestFixture(t, true)
		owner := f.signInPushActor(t, demoEmail(t), newID(t))
		f.bindPushDevice(t, owner, "demo-operator-response-"+newID(t))
		cmd := f.publication(t)
		f.newAssignmentResponder(t, cmd.Location)
		cmd.Animal, cmd.Observations = "bird", []string{}
		item := f.publishForResponse(t, owner.responderActor, cmd)

		f.deliverNotice(t, f.dispatchNotice(t, item.ID, "created", 1))
		f.assertCaseResponse(t, item.ID, owner.access, "open", "no_candidates")
		f.assertResponseObservation(t, item.ID, 1, "no_candidates", nil)
		f.assertOperatorSignal(t, item.ID, owner.responderActor, "no_candidates")
		if f.operatorTaskCount(t, item.ID, "no_response") != 0 {
			t.Fatal("no candidates was also reported as no response")
		}
	})

	t.Run("a late candidate changes the reporter state without another dispatch", func(t *testing.T) {
		f := newCaseTestFixture(t, true)
		id, access := f.reporter(t)
		owner := responderActor{id: id, access: access}
		cmd := f.publication(t)
		item := f.publishForResponse(t, owner, cmd)
		f.assertCaseResponse(t, item.ID, access, "open", "not_evaluated")
		f.deliverNotice(t, f.dispatchNotice(t, item.ID, "created", 1))
		f.assertCaseResponse(t, item.ID, access, "open", "no_candidates")

		candidate := f.newAssignmentResponder(t, cmd.Location)
		f.assertCaseResponse(t, item.ID, access, "open", "waiting_for_acceptance")
		page := decode[casePage[publishedCase]](t, f.api(http.MethodGet, "/me/cases?scope=reported", nil, access, ""), http.StatusOK)
		if len(page.Items) != 1 || page.Items[0].ID != item.ID || page.Items[0].Response != "waiting_for_acceptance" {
			t.Fatal("reported cases did not reflect the late candidate")
		}
		assertInbox(t, f.inbox(candidate.access, ""))
		f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "paused"}, candidate.access, newID(t)).want(t, http.StatusOK)
		f.assertCaseResponse(t, item.ID, access, "open", "no_candidates")
		f.assertOperatorSignal(t, item.ID, owner, "no_candidates")
	})

	for _, tc := range []struct {
		urgency string
		wait    time.Duration
		pause   bool
		claim   bool
	}{
		{urgency: "urgent", wait: 15 * time.Minute},
		{urgency: "standard", wait: 60 * time.Minute},
		{urgency: "urgent", wait: 15 * time.Minute, pause: true},
		{urgency: "urgent", wait: 15 * time.Minute, claim: true},
	} {
		name := tc.urgency + " deadline"
		if tc.pause {
			name = "last candidate pauses before the deadline"
		}
		if tc.claim {
			name = "claim before the deadline suppresses the no-response signal"
		}
		t.Run(name, func(t *testing.T) {
			f := newCaseTestFixture(t, true)
			ownerID, access := f.reporter(t)
			owner := responderActor{id: ownerID, access: access}
			cmd := f.publication(t)
			cmd.Urgency = tc.urgency
			responder := f.newAssignmentResponder(t, cmd.Location)
			item := f.publishForResponse(t, owner, cmd)

			f.deliverNotice(t, f.dispatchNotice(t, item.ID, "created", 1))
			f.assertCaseResponse(t, item.ID, access, "open", "waiting_for_acceptance")
			job, at, deadline := f.responseDeadline(t, item.ID, 1)
			waitingVersion := f.assertResponseObservation(t, item.ID, 1, "waiting_for_acceptance", &deadline)
			if deadline.Sub(at) != tc.wait || !deadline.After(time.Now()) {
				t.Fatalf("wrong deadline: got %v after dispatch, want %v", deadline.Sub(at), tc.wait)
			}
			if f.operatorTaskCount(t, item.ID, "no_response")+f.operatorTaskCount(t, item.ID, "no_candidates") != 0 {
				t.Fatal("coordination work was created before the deadline")
			}
			if tc.pause {
				f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "paused"}, responder.access, newID(t)).want(t, http.StatusOK)
			}
			if tc.claim {
				path := "/cases/" + item.ID + "/claim"
				f.assignmentCommand(path, nil, responder.access, newID(t), 1).want(t, http.StatusOK)
			}
			f.deliverNotice(t, job)
			switch {
			case tc.pause:
				f.assertCaseResponse(t, item.ID, access, "open", "no_candidates")
				f.assertResponseObservation(t, item.ID, 1, "no_candidates", &deadline)
				f.assertOperatorSignal(t, item.ID, owner, "no_candidates")
			case tc.claim:
				f.assertCaseResponse(t, item.ID, access, "accepted", "assigned")
				if f.operatorTaskCount(t, item.ID, "no_response")+f.operatorTaskCount(t, item.ID, "no_candidates") != 0 {
					t.Fatal("a claimed case was escalated as still waiting")
				}
			default:
				f.assertCaseResponse(t, item.ID, access, "open", "waiting_for_acceptance")
				f.assertOperatorSignal(t, item.ID, owner, "no_response")
				if f.assertResponseObservation(t, item.ID, 1, "waiting_for_acceptance", &deadline) != waitingVersion {
					t.Fatal("retained-candidate deadline rewrote the observation")
				}
				f.exec(t, `UPDATE public.outbox_jobs SET status='pending', attempts=0 WHERE id=$1`, job)
				f.deliverNotice(t, job)
				f.assertOperatorSignal(t, item.ID, owner, "no_response")
			}
		})
	}

	t.Run("late empty dispatch acknowledgement rolls back the immediate signal", testEmptyDispatchRollback)
	t.Run("late dispatch acknowledgement rolls back the response schedule", testResponseScheduleRollback)
	t.Run("late signal failure rolls back the paused-candidate observation", testResponseObservationRollback)
	t.Run("reporter signal rolls back at the inbox boundary", testOperatorSignalInboxRollback)
	t.Run("task conflict suppresses derived operator event and inbox", testOperatorSignalTaskConflict)
	t.Run("two workers serialize the real response lease", testOperatorSignalContendedLease)
	t.Run("independent signal transactions contend on one task key", testOperatorSignalUniqueContention)
	t.Run("fresh dispatch preserves a preexisting response schedule key", testResponseScheduleDuplicate)
	t.Run("staff and sweep share inclusive thresholds", testCoordinationThresholds)
	t.Run("staff queue uses configured minutes", testStaffQueueWindows)
	t.Run("stalled sweep respects its thresholds batch and locks", testStalledSweepSelection)
	t.Run("stalled sweep rolls back earlier signals on a later failure", testStalledSweepRollback)
	t.Run("renewed assignment activity clears the stalled task", func(t *testing.T) {
		f := newCaseTestFixture(t, true)
		ownerID, access := f.reporter(t)
		cmd := f.publication(t)
		responder := f.newAssignmentResponder(t, cmd.Location)
		item := f.publishForResponse(t, responderActor{id: ownerID, access: access}, cmd)
		path := "/cases/" + item.ID
		f.assignmentCommand(path+"/claim", nil, responder.access, newID(t), 1).want(t, http.StatusOK)
		f.exec(t, "UPDATE public.cases SET updated_at=clock_timestamp()-interval '16 minutes' WHERE id=$1", item.ID)
		for range 2 {
			if _, err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Process(f.ctx); err != nil {
				t.Fatalf("could not check stale assignment activity: %v", err)
			}
		}
		if f.operatorTaskCount(t, item.ID, "stalled") != 1 {
			t.Fatal("stalled assignment did not raise a unique task")
		}
		assertCleanupDB(t, f, "stalled signal must add exactly one staff event and no inbox",
			`SELECT (SELECT count(*)=1 AND bool_and(e.visibility_class='staff')
				FROM public.case_events e WHERE e.case_id=$1 AND e.type='stalled')
				AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications n JOIN public.case_events e ON e.id=n.event_id
					WHERE e.case_id=$1 AND e.type='stalled')
				AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE case_id=$1 AND type='stalled')`, item.ID)
		f.assignmentCommand(path+"/progress", map[string]string{"event": "departed"}, responder.access, newID(t), 2).want(t, http.StatusOK)
		var cleared bool
		if err := f.db.QueryRow(f.ctx, "SELECT resolved_at IS NOT NULL FROM public.operator_tasks WHERE case_id=$1 AND kind='stalled'",
			item.ID).Scan(&cleared); err != nil || !cleared {
			t.Fatal("new assignment activity did not resolve the stale task")
		}
		f.assertCaseResponse(t, item.ID, access, "in_progress", "assigned")
	})
	t.Run("regional staff resolve and requeue only current scoped work", testStaffOperatorResponse)
	t.Run("private stalled outreach is scoped and atomic", testPrivateOutreach)
	t.Run("push requeue preserves expiry and requires live access", testStaffPushRequeue)
}

func (f caseTestFixture) publishForResponse(t *testing.T, owner responderActor, cmd casePublication) publishedCase {
	t.Helper()
	return f.assertPublished(t, f.createCase(cmd, owner.access, newID(t)), owner.id, cmd)
}

func (f caseTestFixture) responseDeadline(t *testing.T, caseID string, generation int) (string, time.Time, time.Time) {
	t.Helper()
	var job string
	var at, due time.Time
	if err := f.db.QueryRow(f.ctx, `
		SELECT j.id, e.created_at, j.available_at FROM public.outbox_jobs j
		JOIN public.case_events e ON e.id=j.event_id
		WHERE e.case_id=$1 AND j.kind='evaluate_case_response' AND j.dispatch_generation=$2`,
		caseID, generation).Scan(&job, &at, &due); err != nil {
		t.Fatalf("current-generation response job is missing: %v", err)
	}
	return job, at, due
}

func (f caseTestFixture) assertCaseResponse(t *testing.T, caseID, access, status, responseState string) {
	t.Helper()
	reply := f.api(http.MethodGet, "/cases/"+caseID, nil, access, "")
	assertCaseNoStore(t, reply)
	current := decode[publishedCase](t, reply, http.StatusOK)
	if current.Status != status || current.Response != responseState || current.RegionID != f.regionID {
		t.Fatalf("case status and response state are %s and %s, want %s and %s", current.Status, current.Response, status, responseState)
	}
}

func (f caseTestFixture) operatorTaskCount(t *testing.T, id, kind string) int {
	t.Helper()
	var total int
	if err := f.db.QueryRow(f.ctx, `SELECT count(*) FROM public.operator_tasks WHERE case_id=$1 AND kind=$2`, id, kind).Scan(&total); err != nil {
		t.Fatalf("could not count operator tasks: %v", err)
	}
	return total
}

func (f caseTestFixture) assertOperatorSignal(t *testing.T, caseID string, owner responderActor, kind string) {
	t.Helper()
	var id string
	var pushCount int
	if err := f.db.QueryRow(f.ctx, `
		SELECT n.id, (SELECT count(*) FROM public.outbound_push_jobs p WHERE p.notification_id=n.id)
		FROM public.in_app_notifications n WHERE n.case_id=$1 AND n.type=$2 AND n.recipient_id=$3`,
		caseID, kind, owner.id).Scan(&id, &pushCount); err != nil {
		t.Fatalf("missing reporter-only inbox signal: %v", err)
	}
	page := assertInbox(t, f.inbox(owner.access, ""), id)
	assertInboxCase(t, page.Items[0], kind, caseID)
	if total := f.operatorTaskCount(t, caseID, kind); total != 1 || pushCount != 0 {
		t.Fatalf("expected one operator task and zero push jobs, got %d and %d", total, pushCount)
	}
}

func testStaffOperatorResponse(t *testing.T) {
	base := newCaseTestFixture(t, true)
	f := responderTestFixture{caseTestFixture: base, admin: staffAuthFixture{
		fixture: base.fixture,
		origin:  os.Getenv("STAFF_ADMIN_ORIGIN"),
	}}
	staffEmail, staffID := f.admin.staffAccount(t)
	grant := f.grantResponderReviewer(t, staffID)
	staff, factor, _ := f.admin.enrollStaff(t, staffEmail, staffID)
	reason := map[string]string{"reason": "Checked synthetic operator work"}
	ownerID, access := f.reporter(t)
	owner := responderActor{id: ownerID, access: access}

	current := f.publishForResponse(t, owner, f.publication(t))
	f.deliverNotice(t, f.dispatchNotice(t, current.ID, "created", 1))

	foreign := f.caseTestFixture
	foreign.regionID = newID(t)
	f.exec(t, `
		INSERT INTO public.service_regions (id, name, polygon, enabled, timezone, locale, policy_config)
		SELECT $1, 'DEMO Outside Operator Scope', ST_Translate(polygon, 2, 0), true, timezone, locale, policy_config
		FROM public.service_regions WHERE id=$2`, foreign.regionID, f.regionID)
	defer f.exec(t, "UPDATE public.service_regions SET enabled=false WHERE id=$1", foreign.regionID)
	cmd := f.publication(t)
	cmd.Location.Lon += 2
	other := foreign.publishForResponse(t, owner, cmd)
	outsideJob := foreign.dispatchNotice(t, other.ID, "created", 1)
	f.deliverNotice(t, outsideJob)
	var outsideTask string
	if err := f.db.QueryRow(f.ctx, `SELECT id FROM public.operator_tasks WHERE case_id=$1`, other.ID).Scan(&outsideTask); err != nil {
		t.Fatal("outside region did not generate an operator task")
	}

	tasks := func(query string) regionalPage[caseObject] {
		t.Helper()
		reply := f.admin.staff(http.MethodGet, "/operator-tasks"+query, nil, staff, "")
		assertCaseNoStore(t, reply)
		return decode[regionalPage[caseObject]](t, reply, http.StatusOK)
	}
	page := tasks("?kind=no_candidates&state=open&limit=1")
	if len(page.Items) != 1 || page.Next != nil || caseString(page.Items[0], "case_id") != current.ID {
		t.Fatal("task queue did not filter regional scope before paging")
	}
	assertCaseFields(t, page.Items[0], "id", "region_id", "kind", "case_id", "created_at", "due_at", "state")
	taskID := caseString(page.Items[0], "id")
	eventsPath := "/cases/" + current.ID + "/events"
	staffEvents := decode[regionalPage[caseObject]](t, f.admin.staff(http.MethodGet, eventsPath, nil, staff, ""), http.StatusOK)
	if len(staffEvents.Items) != 2 || caseString(staffEvents.Items[1], "type") != "no_candidates" {
		t.Fatal("staff timeline omitted the coordination event")
	}
	reporterEvents := decode[regionalPage[caseObject]](t, f.api(http.MethodGet, eventsPath, nil, access, ""), http.StatusOK)
	if len(reporterEvents.Items) != 1 || caseString(reporterEvents.Items[0], "type") != "created" {
		t.Fatal("mobile timeline exposed staff-only coordination history")
	}
	taskPath := "/operator-tasks/" + taskID + "/resolve"
	wantError(t, f.admin.staff(http.MethodGet, "/operator-tasks?region_id="+foreign.regionID, nil, staff, ""), 403, "ACCESS_DENIED")
	wantError(t, f.admin.staff(http.MethodPost, "/operator-tasks/"+outsideTask+"/resolve", reason, staff, newID(t)), 404, "NOT_FOUND")
	withoutCSRF := staffCredentials{cookie: staff.cookie}
	wantError(t, f.admin.staff(http.MethodPost, taskPath, reason, withoutCSRF, newID(t)), 403, "CSRF_INVALID")
	resolveKey := newID(t)
	resolve := func() response { return f.admin.staff(http.MethodPost, taskPath, reason, staff, resolveKey) }
	taskBefore := f.readTaskResolutionEffects(t, taskID)
	if taskBefore.resolvedAt != "" || taskBefore.caseStatus != "open" || taskBefore.responseState != "no_candidates" ||
		taskBefore.receipts != 0 || taskBefore.audits != 0 {
		t.Fatalf("expected an unmodified real no-candidates task before resolution: %+v", taskBefore)
	}
	f.admin.expireRegionalStepUp(t, staff)
	t.Run("late task audit failure leaves the real task open", func(t *testing.T) {
		f.failLateTaskResolutionAudit(t)
		wantError(t, resolve(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if got := f.readTaskResolutionEffects(t, taskID); got != taskBefore {
			t.Fatalf("late resolution audit changed task or case effects: got %+v, before %+v", got, taskBefore)
		}
		open := tasks("?kind=no_candidates&state=open")
		if len(open.Items) != 1 || caseString(open.Items[0], "id") != taskID {
			t.Fatal("failed resolve removed the original task from the open list")
		}
	})
	assertResolved := func(t *testing.T, r response) {
		t.Helper()
		resolved := decode[caseObject](t, r, http.StatusOK)
		assertCaseFields(t, resolved, "id", "region_id", "kind", "case_id", "created_at", "due_at", "state")
		if caseString(resolved, "id") != taskID || caseString(resolved, "region_id") != f.regionID ||
			caseString(resolved, "state") != "resolved" {
			t.Fatal("resolve did not return the original scoped resolved task")
		}
	}
	t.Run("resolve retries once without locking the parent case or requiring fresh MFA", func(t *testing.T) {
		// Case transitions may lock the case and then retire tasks. The
		// manual Staff action must not wait on that parent case lock.
		if err := pgx.BeginFunc(f.ctx, f.db, func(tx pgx.Tx) error {
			if _, err := tx.Exec(f.ctx, "SELECT id FROM public.cases WHERE id=$1 FOR UPDATE", current.ID); err != nil {
				return err
			}
			first, retry := race(resolve)
			assertResolved(t, first)
			assertResolved(t, retry)
			return nil
		}); err != nil {
			t.Fatalf("could not hold the synthetic parent case lock: %v", err)
		}
	})
	resolvedEffects := f.readTaskResolutionEffects(t, taskID)
	want := taskBefore
	want.resolvedAt, want.receipts, want.audits = resolvedEffects.resolvedAt, 1, 1
	if want.resolvedAt == "" || resolvedEffects != want {
		t.Fatalf("resolution should update only the task and Staff records once: got %+v, want %+v", resolvedEffects, want)
	}
	t.Run("task replay checks the reason and current stored region", func(t *testing.T) {
		padded := map[string]string{"reason": "  " + reason["reason"] + "  "}
		assertResolved(t, f.admin.staff(http.MethodPost, taskPath, padded, staff, resolveKey))
		changed := map[string]string{"reason": "Different synthetic resolution reason"}
		wantError(t, f.admin.staff(http.MethodPost, taskPath, changed, staff, resolveKey), 409, "IDEMPOTENCY_KEY_REUSED")
		wantError(t, f.admin.staff(http.MethodPost, taskPath, reason, staff, newID(t)), 409, "TRANSITION_NOT_ALLOWED")
		// The stored task region, not a current parent location, authorizes replay.
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", current.ID, foreign.regionID)
		t.Cleanup(func() { f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", current.ID, f.regionID) })
		assertResolved(t, resolve())
		f.exec(t, "UPDATE public.cases SET region_id=$2 WHERE id=$1", current.ID, f.regionID)
		f.exec(t, "UPDATE public.operator_tasks SET region_id=$2 WHERE id=$1", taskID, foreign.regionID)
		t.Cleanup(func() { f.exec(t, "UPDATE public.operator_tasks SET region_id=$2 WHERE id=$1", taskID, f.regionID) })
		wantError(t, resolve(), 404, "NOT_FOUND")
		f.exec(t, "UPDATE public.operator_tasks SET region_id=$2 WHERE id=$1", taskID, f.regionID)
		assertResolved(t, resolve())
		if got := f.readTaskResolutionEffects(t, taskID); got != resolvedEffects {
			t.Fatalf("replay or rejection rewrote a resolved task or its queue effects: got %+v, want %+v", got, resolvedEffects)
		}
	})
	f.assertCaseResponse(t, current.ID, access, "open", "no_candidates")
	if len(tasks("?state=open").Items) != 0 {
		t.Fatal("resolved task remained in the open scope")
	}

	cmd = f.publication(t)
	f.newAssignmentResponder(t, cmd.Location)
	waiting := f.publishForResponse(t, owner, cmd)
	f.deliverNotice(t, f.dispatchNotice(t, waiting.ID, "created", 1))
	jobID, _, scheduled := f.responseDeadline(t, waiting.ID, 1)
	f.exec(t, `UPDATE public.outbox_jobs SET status='failed', attempts=5, last_error_code='ATTEMPTS_EXHAUSTED' WHERE id=ANY($1::uuid[])`,
		[]string{jobID, outsideJob})
	// A failed job may be available before its durable response observation.
	// Requeue must honor the later deadline, not merely preserve availability.
	previousAvailability := scheduled.Add(-90 * time.Second)
	f.exec(t, "UPDATE public.outbox_jobs SET available_at=$2 WHERE id=$1", jobID, previousAvailability)
	jobsReply := f.admin.staff(http.MethodGet, "/jobs?state=failed&limit=1", nil, staff, "")
	assertCaseNoStore(t, jobsReply)
	jobs := decode[regionalPage[caseObject]](t, jobsReply, http.StatusOK)
	if len(jobs.Items) != 1 || jobs.Next != nil || caseString(jobs.Items[0], "id") != jobID ||
		caseString(jobs.Items[0], "last_safe_error") != "ATTEMPTS_EXHAUSTED" {
		t.Fatal("job queue did not scope and project the failed job")
	}
	assertCaseFields(t, jobs.Items[0], "id", "region_id", "kind", "state", "attempts", "due_at", "last_safe_error")

	// A real cancellation produces work in the other region. Neither a
	// scoped summary nor the unfiltered staff summary may count that job.
	foreign.assignmentCommand("/cases/"+other.ID+"/cancel", map[string]string{"cancel_reason": "mistake"}, access, newID(t), 1).want(t, http.StatusOK)
	wantError(t, f.admin.staff(http.MethodGet, "/operations", nil, staffCredentials{}, ""), 401, "AUTH_REQUIRED")
	wantError(t, f.admin.staff(http.MethodGet, "/operations?region_id="+foreign.regionID, nil, staff, ""), 403, "ACCESS_DENIED")
	f.checkBacklog(t, staff, "", 0, false)
	summary := decode[caseObject](t, f.admin.staff(http.MethodGet, "/operations?region_id="+url.QueryEscape(f.regionID), nil, staff, ""), http.StatusOK)
	if string(summary["failed_jobs"]) != "1" {
		t.Fatal("operational summary counted failures outside the current staff scope")
	}
	retry := "/jobs/" + jobID + "/requeue"
	retryKey := newID(t)
	f.admin.expireRegionalStepUp(t, staff)
	wantError(t, f.admin.staff(http.MethodPost, retry, reason, staff, retryKey), 403, "STAFF_STEP_UP_REQUIRED")
	f.admin.regionalStepUp(t, staff, factor)
	wantError(t, f.admin.staff(http.MethodPost, "/jobs/"+outsideJob+"/requeue", reason, staff, newID(t)), 404, "NOT_FOUND")
	requeue := func() response { return f.admin.staff(http.MethodPost, retry, reason, staff, retryKey) }
	beforeRetry := f.readCaseOutboxRequeueEffects(t, jobID)
	if beforeRetry.status != "failed" || beforeRetry.errorCode != "ATTEMPTS_EXHAUSTED" || beforeRetry.attempts != 5 ||
		beforeRetry.kind != "evaluate_case_response" || !beforeRetry.availableAt.Equal(previousAvailability) ||
		!beforeRetry.responseDue.Equal(scheduled) || !beforeRetry.responseDue.After(time.Now()) ||
		beforeRetry.jobGeneration != beforeRetry.caseGeneration || beforeRetry.receipts != 0 || beforeRetry.audits != 0 {
		t.Fatalf("unexpected future response job before retry: %+v", beforeRetry)
	}
	t.Run("late outbox retry audit restores the failed job and its deadline", func(t *testing.T) {
		f.failLateCaseOutboxRequeueAudit(t)
		holder := f.holdBlockCase(t, waiting.ID)
		defer holder.Rollback(f.ctx)
		replied := make(chan response, 1)
		go func() { replied <- requeue() }()
		f.waitForBlockProbe(t, holder.Conn().PgConn().PID(), replied)

		probe, err := f.db.Begin(f.ctx)
		if err != nil {
			t.Fatal("could not start the local job-row lock probe")
		}
		defer probe.Rollback(f.ctx)
		var locked string
		if err := probe.QueryRow(f.ctx, "SELECT id::text FROM public.outbox_jobs WHERE id=$1 FOR UPDATE NOWAIT", jobID).Scan(&locked); err != nil || locked != jobID {
			t.Fatal("retry reached the job row before it acquired the parent case")
		}
		if err := probe.Rollback(f.ctx); err != nil {
			t.Fatal("could not release the local job-row probe")
		}
		if err := holder.Commit(f.ctx); err != nil {
			t.Fatal("could not release the parent fixture lock")
		}
		wantError(t, <-replied, http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if got := f.readCaseOutboxRequeueEffects(t, jobID); got != beforeRetry {
			t.Fatalf("late audit changed the original failed job, deadline or receipt: got %+v, before %+v", got, beforeRetry)
		}
		failed := decode[regionalPage[caseObject]](t, f.admin.staff(http.MethodGet,
			"/jobs?kind=case_escalation&state=failed", nil, staff, ""), http.StatusOK)
		if len(failed.Items) != 1 || caseString(failed.Items[0], "id") != jobID ||
			caseString(failed.Items[0], "last_safe_error") != "ATTEMPTS_EXHAUSTED" {
			t.Fatal("late failure removed the failed job from the scoped queue")
		}
	})
	firstRetry, sameRetry := race(requeue)
	for _, reply := range []response{firstRetry, sameRetry} {
		job := decode[caseObject](t, reply, http.StatusOK)
		due, err := time.Parse(time.RFC3339Nano, caseString(job, "due_at"))
		if caseString(job, "id") != jobID || caseString(job, "state") != "ready" || string(job["attempts"]) != "0" ||
			string(job["last_safe_error"]) != "null" || err != nil || !due.Equal(scheduled) {
			t.Fatal("retry did not reset the same job and preserve the actual future response deadline")
		}
	}
	afterRetry := f.readCaseOutboxRequeueEffects(t, jobID)
	wantRetry := beforeRetry
	wantRetry.status, wantRetry.errorCode, wantRetry.attempts, wantRetry.availableAt = "pending", "", 0, scheduled.UTC()
	wantRetry.receipts, wantRetry.audits = 1, 1
	if afterRetry != wantRetry {
		t.Fatalf("successful requeue changed more than the retry budget and availability: got %+v, wantRetry %+v", afterRetry, wantRetry)
	}
	changed := map[string]string{"reason": "Different synthetic outbox retry reason"}
	wantError(t, f.admin.staff(http.MethodPost, retry, changed, staff, retryKey), 409, "IDEMPOTENCY_KEY_REUSED")
	wantError(t, f.admin.staff(http.MethodPost, retry, reason, staff, newID(t)), 409, "JOB_NOT_RETRYABLE")

	t.Run("obsolete dispatch blocks a fresh retry but not the current scoped replay", func(t *testing.T) {
		f.patchCase("/cases/"+waiting.ID, map[string]any{"observations": []string{"visible_injury"}}, access, newID(t), `"1"`).
			want(t, http.StatusOK)
		f.exec(t, "UPDATE public.outbox_jobs SET status='failed',attempts=5,last_error_code='ATTEMPTS_EXHAUSTED' WHERE id=$1", jobID)
		old := f.readCaseOutboxRequeueEffects(t, jobID)
		if old.caseStatus != "open" || old.caseGeneration != afterRetry.caseGeneration+1 ||
			old.jobGeneration != afterRetry.jobGeneration || old.isCurrentDispatch || old.status != "failed" {
			t.Fatalf("the real reporter edit did not leave the old job outside current dispatch: %+v", old)
		}
		wantError(t, f.admin.staff(http.MethodPost, retry, reason, staff, newID(t)), 409, "JOB_NOT_RETRYABLE")
		current := decode[caseObject](t, requeue(), http.StatusOK)
		if caseString(current, "id") != jobID || caseString(current, "state") != "failed" || string(current["attempts"]) != "5" {
			t.Fatal("old requeue receipt did not return the current scoped failed job")
		}
		if got := f.readCaseOutboxRequeueEffects(t, jobID); got != old {
			t.Fatal("obsolete fresh request or old replay rewrote the job or Staff records")
		}
	})
	t.Run("outbox retry rejects a message whose assignment audience ended", func(t *testing.T) {
		chat := f.assignedChat(t)
		messageJob := chat.queueMessageNotice(t, chat.reporter)
		f.exec(t, "UPDATE public.outbox_jobs SET status='failed',attempts=5,last_error_code='ATTEMPTS_EXHAUSTED' WHERE id=$1", messageJob)
		if live := f.readCaseOutboxRequeueEffects(t, messageJob); live.kind != "case_message" || live.audience != 1 || live.status != "failed" {
			t.Fatalf("test message did not have one current delivery recipient: %+v", live)
		}
		chat.assignmentCommand(chat.path+"/release", map[string]string{"reason": "DEMO release changes message audience"},
			chat.assignee.access, newID(t), 2).want(t, http.StatusOK)
		stale := f.readCaseOutboxRequeueEffects(t, messageJob)
		if stale.audience != 0 || stale.status != "failed" || stale.receipts != 0 || stale.audits != 0 {
			t.Fatalf("real release did not remove the previous message audience: %+v", stale)
		}
		wantError(t, f.admin.staff(http.MethodPost, "/jobs/"+messageJob+"/requeue", reason, staff, newID(t)), 409, "JOB_NOT_RETRYABLE")
		if got := f.readCaseOutboxRequeueEffects(t, messageJob); got != stale {
			t.Fatal("retry rewrote a failed message with no current audience or created Staff records")
		}
	})
	for _, cmd := range []struct{ action, target string }{{"requeue", jobID}, {"resolve_task", taskID}} {
		var n int
		if err := f.db.QueryRow(f.ctx, `SELECT count(*) FROM public.staff_audit_events WHERE actor_id=$1 AND region_id=$2 AND target_id=$3 AND action=$4`,
			staffID, f.regionID, cmd.target, cmd.action).Scan(&n); err != nil || n != 1 {
			t.Fatal("command or replay did not preserve exactly one scoped audit event")
		}
	}
	f.admin.expireRegionalStepUp(t, staff)
	wantError(t, requeue(), 403, "STAFF_STEP_UP_REQUIRED")
	f.exec(t, "UPDATE public.staff_grants SET revoked_at=statement_timestamp() WHERE id=$1", grant)
	wantError(t, f.admin.staff(http.MethodGet, "/operations", nil, staff, ""), 403, "ACCESS_DENIED")
	wantError(t, f.admin.staff(http.MethodPost, retry, reason, staff, retryKey), 403, "ACCESS_DENIED")
	wantError(t, f.admin.staff(http.MethodPost, taskPath, reason, staff, resolveKey), 403, "ACCESS_DENIED")
}
