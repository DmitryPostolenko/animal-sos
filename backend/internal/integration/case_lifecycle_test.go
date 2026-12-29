package integration

import (
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"testing"
)

func TestCaseLifecycleIntegration(t *testing.T) {
	if os.Getenv("ASOS_CASE_LIFECYCLE") != "1" {
		t.Skip("requires the isolated Compose API, staff API, PostGIS and Mailpit services")
	}
	t.Run("mobile lifecycle", func(t *testing.T) {
		f := newCaseTestFixture(t, true)
		t.Run("reporter closes unassigned cases", f.testOpenCaseClosure)
		t.Run("assignee progresses and closes an assigned case", f.testAssignedCaseClosure)
	})
	t.Run("staff lifecycle", func(t *testing.T) {
		cases := newCaseTestFixture(t, true)
		f := responderTestFixture{caseTestFixture: cases, admin: staffAuthFixture{
			fixture: cases.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN"),
		}}
		if f.admin.origin == "" {
			t.Fatal("STAFF_ADMIN_ORIGIN is required")
		}
		f.testStaffCaseLifecycle(t)
	})
}

func (f caseTestFixture) testOpenCaseClosure(t *testing.T) {
	reporter, access := f.reporter(t)
	t.Run("completion validates and records a concrete outcome", func(t *testing.T) {
		body := f.publication(t)
		item := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
		path := "/cases/" + item.ID + "/complete"
		before := f.readLifecycleFacts(t, item.ID)
		wantError(t, f.assignmentCommand("/cases/"+item.ID+"/progress", map[string]string{"event": "departed"},
			access, newID(t), 1), http.StatusForbidden, "ACCESS_DENIED")
		wantError(t, f.assignmentCommand(path, map[string]string{"outcome_note": "DEMO assistance provided"},
			access, newID(t), 1), http.StatusBadRequest, "VALIDATION_FAILED")
		wantError(t, f.assignmentCommand(path, map[string]string{"outcome": "assistance_provided", "outcome_note": "  "},
			access, newID(t), 1), http.StatusBadRequest, "VALIDATION_FAILED")
		f.assertLifecycleFacts(t, item.ID, before)

		outcome := map[string]string{"outcome": "assistance_provided", "outcome_note": "DEMO assistance provided"}
		key := newID(t)
		for range 2 {
			reply := f.assignmentCommand(path, outcome, access, key, 1)
			assertCaseNoStore(t, reply)
			completed := decode[caseObject](t, reply, http.StatusOK)
			if caseString(completed, "status") != "completed" || caseString(completed, "outcome") != outcome["outcome"] ||
				caseString(completed, "outcome_note") != outcome["outcome_note"] || string(completed["version"]) != "2" {
				t.Fatal("reporter completion did not preserve the concrete outcome and one version increment")
			}
		}
		wantError(t, f.assignmentCommand(path, outcome, access, newID(t), 2), http.StatusConflict, "TRANSITION_NOT_ALLOWED")
		after := f.readLifecycleFacts(t, item.ID)
		if after.status != "completed" || after.version != 2 || after.activeAssignments != 0 || after.events != before.events+1 ||
			after.jobs <= before.jobs || after.requests != before.requests+1 {
			t.Fatal("reporter completion did not commit one terminal event, outbox work and receipt")
		}
	})
	t.Run("reasoned cancellation and reporter reopening request", func(t *testing.T) {
		body := f.publication(t)
		item := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
		path := "/cases/" + item.ID
		reopen := map[string]string{"reason": "help_still_needed", "note": "DEMO new observation"}
		wantError(t, f.assignmentCommand(path+"/reopen-request", reopen, access, newID(t), 1), http.StatusConflict, "TRANSITION_NOT_ALLOWED")
		wantError(t, f.assignmentCommand(path+"/cancel", map[string]string{"cancel_reason": "other"},
			access, newID(t), 1), http.StatusBadRequest, "VALIDATION_FAILED")
		cancel := f.assignmentCommand(path+"/cancel", map[string]string{"cancel_reason": "mistake"}, access, newID(t), 1)
		assertCaseNoStore(t, cancel)
		cancelled := decode[caseObject](t, cancel, http.StatusOK)
		if caseString(cancelled, "status") != "cancelled" || caseString(cancelled, "cancel_reason") != "mistake" ||
			string(cancelled["version"]) != "2" || string(cancelled["assignment"]) != "null" {
			t.Fatal("reporter cancellation did not close the open case with its reason")
		}
		before := f.readLifecycleFacts(t, item.ID)
		key := newID(t)
		first := assertLifecycleReceipt(t, f.assignmentCommand(path+"/reopen-request", reopen, access, key, 2), item.ID, "reopen_requested")
		second := assertLifecycleReceipt(t, f.assignmentCommand(path+"/reopen-request", reopen, access, key, 2), item.ID, "reopen_requested")
		after := f.readLifecycleFacts(t, item.ID)
		if first != second || after.status != before.status || after.version != before.version || after.activeAssignments != 0 ||
			after.reviews != before.reviews+1 || after.events != before.events+1 || after.jobs != before.jobs+1 {
			t.Fatal("reporter reopening request changed the closed case or queued multiple reviews")
		}
		f.assertReviewHandoff(t, first, "queued")
	})
}

func (f caseTestFixture) testAssignedCaseClosure(t *testing.T) {
	reporter, owner := f.reporter(t)
	body := f.publication(t)
	item := f.assertPublished(t, f.createCase(body, owner, newID(t)), reporter, body)
	path := "/cases/" + item.ID
	progress := func(event, access, key string, version int) response {
		return f.assignmentCommand(path+"/progress", map[string]string{"event": event}, access, key, version)
	}
	previous := f.newAssignmentResponder(t, body.Location)
	current := f.newAssignmentResponder(t, body.Location)
	assertPrivateAssignmentResponse(t, f.assignmentCommand(path+"/claim", nil, previous.access, newID(t), 1), item, previous.id, 2)
	previousKey := newID(t)
	assertPrivateAssignmentResponse(t, progress("animal_located", previous.access, previousKey, 2), item, previous.id, 3)
	assertSafeAssignmentResponse(t, f.assignmentCommand(path+"/release", map[string]string{"reason": "DEMO shift ended"},
		previous.access, newID(t), 3), item, "open")
	assertSafeAssignmentResponse(t, progress("animal_located", previous.access, previousKey, 2), item, "open")
	currentAssignment := assertPrivateAssignmentResponse(t, f.assignmentCommand(path+"/claim", nil, current.access, newID(t), 4), item, current.id, 5)
	active := f.readLifecycleFacts(t, item.ID)
	if active.status != "accepted" || active.activeAssignment != currentAssignment {
		t.Fatal("fixture did not assign the case to the closing responder")
	}

	const handover = "DEMO transferred the animal to a clinic"
	outcome := map[string]string{"outcome": "handed_over", "outcome_note": handover}
	complete := func(access, key string, version int) response {
		return f.assignmentCommand(path+"/complete", outcome, access, key, version)
	}
	read := func(access string) response { return f.api(http.MethodGet, path, nil, access, "") }
	events := func(access string) response { return f.api(http.MethodGet, path+"/events", nil, access, "") }
	cancel := func(access, key string, version int) response {
		return f.assignmentCommand(path+"/cancel", map[string]string{"cancel_reason": "withdrawn", "note": "DEMO reporter concern"}, access, key, version)
	}
	wantError(t, progress("departed", owner, newID(t), active.version), http.StatusForbidden, "ACCESS_DENIED")
	wantError(t, progress("departed", previous.access, newID(t), active.version), http.StatusForbidden, "ACCESS_DENIED")
	wantError(t, complete(owner, newID(t), active.version), http.StatusForbidden, "ACCESS_DENIED")
	wantError(t, cancel(current.access, newID(t), active.version), http.StatusForbidden, "ACCESS_DENIED")
	f.assertLifecycleFacts(t, item.ID, active)

	cancelKey := newID(t)
	t.Run("a failed handoff rolls back the staff review, event and receipt", func(t *testing.T) {
		f.failAssignmentOutbox(t, "cancel_requested")
		wantError(t, cancel(owner, cancelKey, active.version), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		f.assertLifecycleFacts(t, item.ID, active)
	})
	withdrawal := assertLifecycleReceipt(t, cancel(owner, cancelKey, active.version), item.ID, "cancel_requested")
	if assertLifecycleReceipt(t, cancel(owner, cancelKey, active.version), item.ID, "cancel_requested") != withdrawal {
		t.Fatal("cancellation replay changed the review receipt")
	}
	activeAfterReview := f.readLifecycleFacts(t, item.ID)
	if activeAfterReview.status != "accepted" || activeAfterReview.activeAssignments != 1 || activeAfterReview.version != active.version ||
		activeAfterReview.activeAssignment != currentAssignment || activeAfterReview.reviews != active.reviews+1 ||
		activeAfterReview.events != active.events+1 || activeAfterReview.jobs != active.jobs+1 {
		t.Fatal("reporter cancellation request did not preserve the current coordination")
	}
	f.assertReviewHandoff(t, withdrawal, "queued")
	assertPrivateAssignmentResponse(t, read(current.access), item, current.id, activeAfterReview.version)
	history := path + "/events?limit=1"
	privatePage := decode[casePage[caseObject]](t, f.api(http.MethodGet, history, nil, current.access, ""), http.StatusOK)
	if privatePage.View != "private" || privatePage.Next == nil {
		t.Fatal("active assignment did not have a private history cursor")
	}
	privateHistory := history + "&cursor=" + url.QueryEscape(*privatePage.Next)

	departKey := newID(t)
	departed := decode[publishedCase](t, progress("departed", current.access, departKey, activeAfterReview.version), http.StatusOK)
	if departed.Status != "in_progress" || departed.Version != activeAfterReview.version+1 ||
		departed.Assignment == nil || departed.Location == nil {
		t.Fatal("departure did not advance the case with the current exact-data grant")
	}
	firstMilestone := f.readLifecycleFacts(t, item.ID)
	wantError(t, progress("arrived", current.access, newID(t), activeAfterReview.version), http.StatusConflict, "VERSION_CONFLICT")
	wantError(t, progress("arrived", current.access, departKey, activeAfterReview.version), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	f.assertLifecycleFacts(t, item.ID, firstMilestone)
	for _, reply := range []response{
		progress("departed", current.access, departKey, activeAfterReview.version),
		progress("departed", current.access, newID(t), departed.Version),
	} {
		assertCaseNoStore(t, reply)
		view := decode[publishedCase](t, reply, http.StatusOK)
		if view.Status != departed.Status || view.Version != departed.Version {
			t.Fatal("repeated milestone unexpectedly changed the revision or status")
		}
	}
	afterRepeat := f.readLifecycleFacts(t, item.ID)
	if afterRepeat.events != firstMilestone.events || afterRepeat.jobs != firstMilestone.jobs || afterRepeat.version != firstMilestone.version ||
		firstMilestone.events != activeAfterReview.events+1 || firstMilestone.jobs <= activeAfterReview.jobs {
		t.Fatal("repeated milestone changed history or notification outbox")
	}

	version := departed.Version
	for _, event := range []string{"arrived", "animal_located", "animal_secured", "specialist_requested", "handover_recorded"} {
		view := decode[publishedCase](t, progress(event, current.access, newID(t), version), http.StatusOK)
		if view.Version != version+1 || view.Status != "in_progress" {
			t.Fatalf("milestone %s did not preserve in-progress coordination", event)
		}
		version = view.Version
	}
	before := f.readLifecycleFacts(t, item.ID)
	completeKey := newID(t)
	t.Run("completion rolls back with the outbox", func(t *testing.T) {
		f.failAssignmentOutbox(t, "completed")
		wantError(t, complete(current.access, completeKey, version), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		f.assertLifecycleFacts(t, item.ID, before)
	})
	assertLifecycleSummary(t, complete(current.access, completeKey, version), item.ID, "completed", "handed_over", "")
	assertLifecycleSummary(t, complete(current.access, completeKey, version), item.ID, "completed", "handed_over", "")
	assertLifecycleSummary(t, read(current.access), item.ID, "completed", "handed_over", "")
	assertLifecycleSummary(t, progress("departed", current.access, departKey, active.version), item.ID, "completed", "handed_over", "")
	wantError(t, progress("animal_located", previous.access, previousKey, 2), http.StatusNotFound, "NOT_FOUND")
	closed := f.readLifecycleFacts(t, item.ID)
	if closed.status != "completed" || closed.version != version+1 || closed.activeAssignments != 0 || closed.events != before.events+1 ||
		closed.jobs <= before.jobs || closed.requests != before.requests+1 || closed.closingAssignment != currentAssignment || closed.closingEvent == "" {
		t.Fatal("completion did not atomically record the closing assignment, event, outbox and replay receipt")
	}
	// The receipt acknowledges the original request, even after resolution.
	if assertLifecycleReceipt(t, cancel(owner, cancelKey, active.version), item.ID, "cancel_requested") != withdrawal {
		t.Fatal("late cancellation replay replaced the original request")
	}
	wantError(t, cancel(owner, newID(t), active.version), http.StatusConflict, "VERSION_CONFLICT")
	f.assertLifecycleFacts(t, item.ID, closed)
	f.assertReviewHandoff(t, withdrawal, "resolved")
	ownerView := decode[caseObject](t, read(owner), http.StatusOK)
	if caseString(ownerView, "outcome_note") != handover || caseString(ownerView, "outcome") != "handed_over" ||
		string(ownerView["assignment"]) != "null" {
		t.Fatal("reporter did not see the concrete handover with the assignment ended")
	}
	var privateNotePersisted bool
	if err := f.db.QueryRow(f.ctx, `
		SELECT outcome_note = $2 AND NOT EXISTS (
		    SELECT 1 FROM public.case_events WHERE case_id = $1 AND strpos(safe_payload::text, $2) > 0
		) FROM public.cases WHERE id = $1`, item.ID, handover).Scan(&privateNotePersisted); err != nil || !privateNotePersisted {
		t.Fatal("the handover note was missing or persisted in a safe event payload")
	}

	assertLifecycleClosingEvent(t, events(current.access), closed.closingEvent, "completed")
	reporterTimeline := decode[casePage[caseObject]](t, events(owner), http.StatusOK)
	if reporterTimeline.View != "private" || reporterTimeline.Next != nil || len(reporterTimeline.Items) == 0 {
		t.Fatal("reporter did not receive the private history")
	}
	finalEvent := reporterTimeline.Items[len(reporterTimeline.Items)-1]
	assertCaseFields(t, finalEvent, "id", "type", "created_at", "actor_label", "outcome", "observation")
	if caseString(finalEvent, "id") != closed.closingEvent || caseString(finalEvent, "type") != "completed" ||
		caseString(finalEvent, "outcome") != "handed_over" || string(finalEvent["observation"]) != "null" {
		t.Fatal("reporter history did not preserve the recorded handover outcome")
	}
	wantError(t, f.api(http.MethodGet, privateHistory, nil, current.access, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	const acceptedPath = "/me/cases?scope=accepted"
	const activePath = "/responder/cases?scope=active"
	assertAcceptedSummary := func() {
		t.Helper()
		page := f.readLifecycleCasePage(t, acceptedPath, current.access, "accepted")
		if len(page.Items) != 1 || page.Next != nil {
			t.Fatal("accepted case list omitted the closing assignee's summary")
		}
		assertLifecycleSummaryItem(t, page.Items[0], item.ID, "completed", "handed_over", "")
	}
	assertAcceptedSummary()
	if page := f.readLifecycleCasePage(t, activePath, current.access, "active"); len(page.Items) != 0 || page.Next != nil {
		t.Fatal("active responder list retained a closed case")
	}
	f.assertAssignmentLists(t, previous, item, assignmentFacts{})
	for _, access := range []string{previous.access, ""} {
		wantError(t, read(access), http.StatusNotFound, "NOT_FOUND")
		wantError(t, events(access), http.StatusNotFound, "NOT_FOUND")
	}
	for _, users := range [][2]string{{reporter, current.id}, {current.id, reporter}} {
		f.exec(t, "INSERT INTO public.user_blocks (blocker_id, blocked_user_id) VALUES ($1, $2)", users[0], users[1])
		wantError(t, read(current.access), http.StatusNotFound, "NOT_FOUND")
		wantError(t, events(current.access), http.StatusNotFound, "NOT_FOUND")
		wantError(t, complete(current.access, completeKey, version), http.StatusNotFound, "NOT_FOUND")
		f.assertAssignmentLists(t, current, item, assignmentFacts{})
		f.exec(t, "DELETE FROM public.user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2", users[0], users[1])
	}
	// Move only the closure clock so the transition receipt remains independently live.
	f.exec(t, "UPDATE public.cases SET closed_at = statement_timestamp() - interval '6 days' WHERE id = $1", item.ID)
	assertLifecycleSummary(t, read(current.access), item.ID, "completed", "handed_over", "")
	assertLifecycleClosingEvent(t, events(current.access), closed.closingEvent, "completed")
	assertAcceptedSummary()
	f.exec(t, "UPDATE public.cases SET closed_at = statement_timestamp() - interval '7 days' WHERE id = $1", item.ID)
	wantError(t, read(current.access), http.StatusNotFound, "NOT_FOUND")
	wantError(t, events(current.access), http.StatusNotFound, "NOT_FOUND")
	wantError(t, complete(current.access, completeKey, version), http.StatusNotFound, "NOT_FOUND")
	f.assertAssignmentLists(t, current, item, assignmentFacts{})
	f.exec(t, "UPDATE public.cases SET closed_at = statement_timestamp() WHERE id = $1", item.ID)
	assertLifecycleSummary(t, read(current.access), item.ID, "completed", "handed_over", "")
	f.assertLifecycleFacts(t, item.ID, closed)

	t.Run("accepted list pages over active and closed grants", func(t *testing.T) {
		body := f.publication(t)
		other := f.assertPublished(t, f.createCase(body, owner, newID(t)), reporter, body)
		assertPrivateAssignmentResponse(t, f.assignmentCommand("/cases/"+other.ID+"/claim", nil, current.access, newID(t), 1), other, current.id, 2)

		paged := acceptedPath + "&limit=1"
		first := f.readLifecycleCasePage(t, paged, current.access, "accepted")
		if len(first.Items) != 1 || first.Next == nil || caseString(first.Items[0], "id") != other.ID ||
			caseString(first.Items[0], "status") != "accepted" || string(first.Items[0]["location"]) == "null" || len(first.Items[0]["location"]) == 0 {
			t.Fatal("accepted case list did not return the newer active assignment first")
		}
		cursor := "&cursor=" + url.QueryEscape(*first.Next)
		second := f.readLifecycleCasePage(t, paged+cursor, current.access, "accepted")
		if len(second.Items) != 1 || second.Next != nil {
			t.Fatal("accepted case list did not paginate to the closing summary")
		}
		assertLifecycleSummaryItem(t, second.Items[0], item.ID, "completed", "handed_over", "")
		wantError(t, f.api(http.MethodGet, paged+cursor, nil, previous.access, ""), http.StatusBadRequest, "VALIDATION_FAILED")
		wantError(t, f.api(http.MethodGet, activePath+cursor, nil, current.access, ""), http.StatusBadRequest, "VALIDATION_FAILED")
		active := f.readLifecycleCasePage(t, activePath, current.access, "active")
		if len(active.Items) != 1 || active.Next != nil || caseString(active.Items[0], "id") != other.ID {
			t.Fatal("active responder list did not keep only the current assignment")
		}
	})

	// Reopen the stored case while leaving its receipt and ended assignment in place.
	f.exec(t, `UPDATE public.cases SET status = 'open', closed_at = NULL, outcome = NULL, outcome_note = NULL,
		closing_assignment_id = NULL, closing_event_id = NULL, updated_at = statement_timestamp(),
		version = version + 1, dispatch_generation = dispatch_generation + 1 WHERE id = $1`, item.ID)
	reopened := f.readLifecycleFacts(t, item.ID)
	wantError(t, complete(current.access, completeKey, version), http.StatusNotFound, "NOT_FOUND")
	assertSafeAssignmentResponse(t, progress("departed", current.access, departKey, active.version), item, "open")
	f.api(http.MethodPost, "/auth/logout", nil, current.access, "").want(t, http.StatusNoContent)
	wantError(t, read(current.access), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, events(current.access), http.StatusUnauthorized, "AUTH_REQUIRED")
	wantError(t, complete(current.access, completeKey, version), http.StatusUnauthorized, "AUTH_REQUIRED")
	f.assertLifecycleFacts(t, item.ID, reopened)
}

func assertLifecycleReceipt(t *testing.T, reply response, caseID, kind string) string {
	t.Helper()
	assertCaseNoStore(t, reply)
	receipt := decode[caseObject](t, reply, http.StatusAccepted)
	assertCaseFields(t, receipt, "id", "case_id", "type", "state", "created_at")
	if caseString(receipt, "id") == "" || caseString(receipt, "case_id") != caseID ||
		caseString(receipt, "type") != kind || caseString(receipt, "state") != "queued" || caseString(receipt, "created_at") == "" {
		t.Fatal("case review response was missing its queued receipt")
	}
	return caseString(receipt, "id")
}

func assertLifecycleSummary(t *testing.T, reply response, caseID, status, outcome, reason string) {
	t.Helper()
	assertCaseNoStore(t, reply)
	assertLifecycleSummaryItem(t, decode[caseObject](t, reply, http.StatusOK), caseID, status, outcome, reason)
}

func assertLifecycleSummaryItem(t *testing.T, view caseObject, caseID, status, outcome, reason string) {
	t.Helper()
	assertCaseFields(t, view, "id", "status", "closed_at", "outcome", "cancel_reason")
	if caseString(view, "id") != caseID || caseString(view, "status") != status || caseString(view, "closed_at") == "" ||
		caseString(view, "outcome") != outcome || caseString(view, "cancel_reason") != reason {
		t.Fatal("closure grant did not return the safe terminal summary")
	}
}

func (f caseTestFixture) readLifecycleCasePage(t *testing.T, path, access, scope string) casePage[caseObject] {
	t.Helper()
	reply := f.api(http.MethodGet, path, nil, access, "")
	assertCaseNoStore(t, reply)
	page := decode[casePage[caseObject]](t, reply, http.StatusOK)
	if page.Scope != scope || page.Items == nil {
		t.Fatal("case list did not return the requested scope and an item array")
	}
	return page
}

func assertLifecycleClosingEvent(t *testing.T, reply response, eventID, kind string) {
	t.Helper()
	assertCaseNoStore(t, reply)
	page := decode[casePage[caseObject]](t, reply, http.StatusOK)
	if page.View != "safe" || len(page.Items) != 1 || page.Next != nil || caseString(page.Items[0], "id") != eventID {
		t.Fatal("closure grant did not return only the registered closing event")
	}
	assertEvent(t, page.Items[0], kind, false)
}

type lifecycleFacts struct {
	status, activeAssignment, closingAssignment, closingEvent, duplicateOf string
	version, dispatch, activeAssignments, events, jobs, requests, reviews  int
}

func (f caseTestFixture) readLifecycleFacts(t *testing.T, id string) lifecycleFacts {
	t.Helper()
	var facts lifecycleFacts
	if err := f.db.QueryRow(f.ctx, `
		SELECT c.status, c.version, c.dispatch_generation,
		       coalesce(a.id::text, ''), coalesce(c.closing_assignment_id::text, ''),
		       coalesce(c.closing_event_id::text, ''), coalesce(c.duplicate_of_case_id::text, ''),
		       (SELECT count(*) FROM public.case_assignments WHERE case_id = c.id AND ended_at IS NULL),
		       (SELECT count(*) FROM public.case_events WHERE case_id = c.id),
		       (SELECT count(*) FROM public.outbox_jobs o JOIN public.case_events e ON e.id = o.event_id WHERE e.case_id = c.id),
		       (SELECT count(*) FROM public.case_transition_requests WHERE case_id = c.id),
		       (SELECT count(*) FROM public.case_review_requests WHERE case_id = c.id)
		FROM public.cases c LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.ended_at IS NULL
		WHERE c.id = $1`, id).Scan(&facts.status, &facts.version, &facts.dispatch,
		&facts.activeAssignment, &facts.closingAssignment, &facts.closingEvent, &facts.duplicateOf,
		&facts.activeAssignments, &facts.events, &facts.jobs, &facts.requests, &facts.reviews); err != nil {
		t.Fatal("could not read lifecycle and transaction facts")
	}
	return facts
}

func (f caseTestFixture) assertLifecycleFacts(t *testing.T, id string, want lifecycleFacts) {
	t.Helper()
	if got := f.readLifecycleFacts(t, id); got != want {
		t.Fatalf("lifecycle facts changed: got %+v, want %+v", got, want)
	}
}

func (f responderTestFixture) testStaffCaseLifecycle(t *testing.T) {
	staffEmail, staffID := f.admin.staffAccount(t)
	f.grantResponderReviewer(t, staffID)
	staff, factor, _ := f.admin.enrollStaff(t, staffEmail, staffID)

	reporter, owner := f.reporter(t)
	body := f.publication(t)
	source := f.assertPublished(t, f.createCase(body, owner, newID(t)), reporter, body)
	other := f.caseTestFixture
	other.regionID = newID(t)
	f.exec(t, `
		INSERT INTO public.service_regions (id, name, polygon, enabled, timezone, locale, policy_config)
		SELECT $1, 'DEMO Other Case Coverage', ST_Translate(polygon, 2, 0), true, timezone, locale, policy_config
		FROM public.service_regions WHERE id = $2`, other.regionID, f.regionID)
	defer f.exec(t, "UPDATE public.service_regions SET enabled = false WHERE id = $1", other.regionID)
	otherBody := f.publication(t)
	otherBody.Location.Lon += 2
	target := other.assertPublished(t, f.createCase(otherBody, owner, newID(t)), reporter, otherBody)
	assignee := f.newAssignmentResponder(t, body.Location)
	sourcePath, targetPath := "/cases/"+source.ID, "/cases/"+target.ID

	queue := func(query string) casePage[caseObject] {
		t.Helper()
		reply := f.admin.staff(http.MethodGet, "/cases"+query, nil, staff, "")
		assertCaseNoStore(t, reply)
		return decode[casePage[caseObject]](t, reply, http.StatusOK)
	}
	initialQueue := queue("?status=open&unassigned=true&urgent=true&limit=1")
	if len(initialQueue.Items) != 1 || caseString(initialQueue.Items[0], "id") != source.ID || initialQueue.Next != nil {
		t.Fatal("staff queue did not apply scope before paging")
	}
	assertCaseFields(t, initialQueue.Items[0], "id", "region_id", "animal_type", "situation", "status", "urgency",
		"version", "assigned", "stale", "updated_at", "review_pending")
	wantError(t, f.admin.staff(http.MethodGet, targetPath, nil, staff, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.admin.staff(http.MethodGet, "/cases?region_id="+other.regionID, nil, staff, ""), http.StatusForbidden, "ACCESS_DENIED")

	t.Run("candidate reads require a session, case scope and current version", func(t *testing.T) {
		read := f.admin.assignmentCandidates
		wantError(t, read(staffCredentials{}, source.ID, 1, ""), http.StatusUnauthorized, "AUTH_REQUIRED")
		wantError(t, read(staff, target.ID, 1, ""), http.StatusNotFound, "NOT_FOUND")
		wantError(t, read(staff, source.ID, 0, ""), http.StatusPreconditionRequired, "VERSION_REQUIRED")
		wantError(t, read(staff, source.ID, 2, ""), http.StatusConflict, "VERSION_CONFLICT")
		wantError(t, read(staff, source.ID, 1, "?region_id="+f.regionID), http.StatusBadRequest, "VALIDATION_FAILED")
	})

	assign := map[string]string{"responder_id": assignee.id, "reason": "DEMO appoint a qualified responder"}
	assignKey := newID(t)
	f.admin.expireRegionalStepUp(t, staff)
	wantError(t, f.admin.staffLifecycleCommand(sourcePath+"/assign", assign, staff, assignKey, 1), http.StatusForbidden, "STAFF_STEP_UP_REQUIRED")
	f.admin.regionalStepUp(t, staff, factor)
	withoutCSRF := staffCredentials{cookie: staff.cookie}
	wantError(t, f.admin.staffLifecycleCommand(sourcePath+"/assign", assign, withoutCSRF, assignKey, 1), http.StatusForbidden, "CSRF_INVALID")
	assigned := decode[caseObject](t, f.admin.staffLifecycleCommand(sourcePath+"/assign", assign, staff, assignKey, 1), http.StatusOK)
	if caseString(assigned, "status") != "accepted" || string(assigned["version"]) != "2" {
		t.Fatal("scoped staff assignment did not advance the case")
	}
	previousAssignment := assertPrivateAssignmentResponse(t, f.api(http.MethodGet, sourcePath, nil, assignee.access, ""), source, assignee.id, 2)
	replacement := f.newAssignmentResponder(t, body.Location)
	assignmentID := f.testStaffReplacement(t, staff, staffID, source, assignee, replacement, previousAssignment)
	assignee = replacement
	arrive := map[string]string{"event": "arrived", "reason": "DEMO confirm arrival"}
	arrived := decode[caseObject](t, f.admin.staffLifecycleCommand(sourcePath+"/progress", arrive, staff, newID(t), 3), http.StatusOK)
	if caseString(arrived, "status") != "in_progress" || string(arrived["version"]) != "4" {
		t.Fatal("staff arrival did not advance the assigned case")
	}
	t.Run("staff history is scoped and paged in event order", func(t *testing.T) {
		wantError(t, f.admin.staff(http.MethodGet, targetPath+"/events", nil, staff, ""), http.StatusNotFound, "NOT_FOUND")
		read := func(suffix string) casePage[caseObject] {
			t.Helper()
			reply := f.admin.staff(http.MethodGet, sourcePath+"/events?limit=1"+suffix, nil, staff, "")
			assertCaseNoStore(t, reply)
			return decode[casePage[caseObject]](t, reply, http.StatusOK)
		}
		first := read("")
		if first.View != "private" || len(first.Items) != 1 || caseString(first.Items[0], "type") != "created" || first.Next == nil {
			t.Fatal("missing first staff event or cursor")
		}
		second := read("&cursor=" + url.QueryEscape(*first.Next))
		if second.View != "private" || len(second.Items) != 1 || caseString(second.Items[0], "type") != "assigned" || caseString(first.Items[0], "id") == caseString(second.Items[0], "id") {
			t.Fatal("staff cursor did not advance to the assignment")
		}
	})
	reviewID := assertLifecycleReceipt(t, f.assignmentCommand(sourcePath+"/cancel", map[string]string{"cancel_reason": "duplicate"},
		owner, newID(t), 4), source.ID, "cancel_requested")
	f.assertReviewHandoff(t, reviewID, "queued")
	activeQueue := queue("?status=in_progress")
	if len(activeQueue.Items) != 1 || caseString(activeQueue.Items[0], "id") != source.ID ||
		string(activeQueue.Items[0]["assigned"]) != "true" || string(activeQueue.Items[0]["review_pending"]) != "true" {
		t.Fatal("staff queue did not expose the active case and its requested review")
	}

	const mergeReason = "DEMO confirm overlapping reports"
	mergeKey := newID(t)
	merge := func(sourceVersion, targetVersion int) response {
		return f.admin.staffLifecycleCommand(sourcePath+"/merge", map[string]any{
			"target_case_id": target.ID, "target_version": targetVersion, "reason": mergeReason,
		}, staff, mergeKey, sourceVersion)
	}
	beforeSource, beforeTarget := f.readLifecycleFacts(t, source.ID), f.readLifecycleFacts(t, target.ID)
	wantError(t, merge(beforeSource.version, beforeTarget.version), http.StatusNotFound, "NOT_FOUND")
	f.assertLifecycleFacts(t, source.ID, beforeSource)
	f.assertLifecycleFacts(t, target.ID, beforeTarget)
	otherGrant := newID(t)
	f.exec(t, "INSERT INTO public.staff_grants (id, account_id, role, region_id) VALUES ($1, $2, 'moderator', $3)", otherGrant, staffID, other.regionID)

	compare := f.admin.staff(http.MethodPost, sourcePath+"/compare", map[string]string{"target_case_id": target.ID, "reason": mergeReason}, staff, "")
	assertCaseNoStore(t, compare)
	pair := decode[staffLifecyclePair](t, compare, http.StatusOK)
	if caseString(pair.Source, "id") != source.ID || caseString(pair.Target, "id") != target.ID {
		t.Fatal("staff comparison did not return the two independently scoped records")
	}
	for _, versions := range [][2]int{{beforeSource.version - 1, beforeTarget.version}, {beforeSource.version, beforeTarget.version + 1}} {
		wantError(t, merge(versions[0], versions[1]), http.StatusConflict, "VERSION_CONFLICT")
		f.assertLifecycleFacts(t, source.ID, beforeSource)
		f.assertLifecycleFacts(t, target.ID, beforeTarget)
	}
	assertMergeWrites := func(t *testing.T, audits, receipts int) {
		t.Helper()
		var gotAudits, gotReceipts int
		if err := f.db.QueryRow(f.ctx, `SELECT
			(SELECT count(*) FROM public.staff_audit_events WHERE actor_id = $1 AND action = 'change_status' AND reason = $4
			    AND ((target_id = $2 AND region_id = $5) OR (target_id = $3 AND region_id = $6))),
			(SELECT count(*) FROM public.staff_directory_requests WHERE actor_id = $1 AND operation = 'case_merge' AND result_id = $2)`,
			staffID, source.ID, target.ID, mergeReason, f.regionID, other.regionID).Scan(&gotAudits, &gotReceipts); err != nil ||
			gotAudits != audits || gotReceipts != receipts {
			t.Fatal("merge audit and idempotency records did not match the committed operation")
		}
	}
	t.Run("target outbox failure rolls back both halves", func(t *testing.T) {
		f.failAssignmentOutbox(t, "case_updated")
		wantError(t, merge(beforeSource.version, beforeTarget.version), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		f.assertLifecycleFacts(t, source.ID, beforeSource)
		f.assertLifecycleFacts(t, target.ID, beforeTarget)
		assertMergeWrites(t, 0, 0)
	})
	merged := func() staffLifecyclePair {
		reply := merge(beforeSource.version, beforeTarget.version)
		assertCaseNoStore(t, reply)
		return decode[staffLifecyclePair](t, reply, http.StatusOK)
	}
	result := merged()
	if caseString(result.Source, "status") != "cancelled" || caseString(result.Source, "cancel_reason") != "duplicate" ||
		caseString(result.Source, "duplicate_of_case_id") != target.ID || string(result.Source["assignment"]) != "null" ||
		caseString(result.Target, "status") != "open" || string(result.Target["duplicate_of_case_id"]) != "null" {
		t.Fatal("staff merge did not cancel and link the source independently of the active target")
	}
	afterSource, afterTarget := f.readLifecycleFacts(t, source.ID), f.readLifecycleFacts(t, target.ID)
	if afterSource.version != beforeSource.version+1 || afterTarget.version != beforeTarget.version+1 || afterSource.activeAssignments != 0 ||
		afterSource.closingAssignment != assignmentID || afterSource.events != beforeSource.events+1 || afterTarget.events != beforeTarget.events+1 ||
		afterSource.jobs <= beforeSource.jobs || afterTarget.jobs <= beforeTarget.jobs {
		t.Fatal("staff merge did not commit both revisions, preserve both histories and close the source assignment")
	}
	assertLifecycleSummary(t, f.api(http.MethodGet, sourcePath, nil, assignee.access, ""), source.ID, "cancelled", "", "duplicate")
	assertLifecycleClosingEvent(t, f.api(http.MethodGet, sourcePath+"/events", nil, assignee.access, ""), afterSource.closingEvent, "cancelled")
	wantError(t, f.admin.assignmentCandidates(staff, source.ID, afterSource.version, ""), http.StatusConflict, "TRANSITION_NOT_ALLOWED")
	f.assertReviewHandoff(t, reviewID, "resolved")
	if replay := merged(); !reflect.DeepEqual(replay, result) {
		t.Fatal("authorized replay did not return both committed records")
	}
	f.exec(t, "UPDATE public.staff_grants SET revoked_at = statement_timestamp() WHERE id = $1", otherGrant)
	wantError(t, merge(beforeSource.version, beforeTarget.version), http.StatusNotFound, "NOT_FOUND")
	assertMergeWrites(t, 2, 1)
	f.assertLifecycleFacts(t, source.ID, afterSource)
	f.assertLifecycleFacts(t, target.ID, afterTarget)

	reopen := map[string]string{"reason": "DEMO coordinator confirmed another observation"}
	reopenReceipt := assertLifecycleReceipt(t, f.assignmentCommand(sourcePath+"/reopen-request", map[string]string{
		"reason": "help_still_needed", "note": "DEMO later observation",
	}, owner, newID(t), afterSource.version), source.ID, "reopen_requested")
	beforeReopening := f.readLifecycleFacts(t, source.ID)
	if beforeReopening.status != afterSource.status || beforeReopening.version != afterSource.version ||
		beforeReopening.dispatch != afterSource.dispatch || beforeReopening.activeAssignments != 0 ||
		beforeReopening.events != afterSource.events+1 || beforeReopening.jobs != afterSource.jobs+1 ||
		beforeReopening.reviews != afterSource.reviews+1 {
		t.Fatal("reporter reopening request did not queue one review while preserving the terminal case")
	}
	f.assertReviewHandoff(t, reopenReceipt, "queued")
	closedQueue := queue("?status=cancelled")
	if len(closedQueue.Items) != 1 || caseString(closedQueue.Items[0], "id") != source.ID ||
		string(closedQueue.Items[0]["review_pending"]) != "true" {
		t.Fatal("staff queue lost the pending review of the closed case")
	}
	t.Run("legacy review handoffs", func(t *testing.T) {
		f.testReviewMigration(t, source.ID, reopenReceipt)
	})
	reopened := decode[caseObject](t, f.admin.staffLifecycleCommand(sourcePath+"/reopen", reopen, staff, newID(t), beforeReopening.version), http.StatusOK)
	if caseString(reopened, "status") != "open" || string(reopened["closed_at"]) != "null" || string(reopened["cancel_reason"]) != "null" {
		t.Fatal("staff reopening did not clear the terminal case status and reason")
	}
	afterReopening := f.readLifecycleFacts(t, source.ID)
	if afterReopening.version != beforeReopening.version+1 || afterReopening.dispatch != beforeReopening.dispatch+1 ||
		afterReopening.events != beforeReopening.events+1 || afterReopening.jobs != beforeReopening.jobs+1 ||
		afterReopening.closingAssignment != "" || afterReopening.closingEvent != "" || afterReopening.activeAssignments != 0 {
		t.Fatal("staff reopening did not establish a new dispatch generation and revoke the closing grant")
	}
	f.assertReviewHandoff(t, reopenReceipt, "resolved")
	reopenedQueue := queue("?status=open")
	if len(reopenedQueue.Items) != 1 || caseString(reopenedQueue.Items[0], "id") != source.ID ||
		string(reopenedQueue.Items[0]["review_pending"]) != "false" {
		t.Fatal("staff queue retained a pending review after reopening")
	}
	reopenedView := f.api(http.MethodGet, sourcePath, nil, assignee.access, "")
	assertCaseNoStore(t, reopenedView)
	preAccept := decode[caseObject](t, reopenedView, http.StatusOK)
	assertCaseFields(t, preAccept, "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district",
		"observations", "urgency", "version", "approximate_distance_m", "media_placeholders")
	if caseString(preAccept, "status") != "open" || caseString(preAccept, "id") != source.ID {
		t.Fatal("the former assignee did not receive the reopened case's pre-accept view")
	}
}

func (f responderTestFixture) testStaffReplacement(
	t *testing.T, staff staffCredentials, staffID string, item publishedCase, previous, replacement responderActor, previousAssignment string,
) string {
	t.Helper()
	path := "/cases/" + item.ID
	before := f.readLifecycleFacts(t, item.ID)
	list := candidatePage(t, f.admin.assignmentCandidates(staff, item.ID, before.version, ""))
	if len(list.Items) != 1 || caseString(list.Items[0], "responder_id") != replacement.id || list.Next != nil {
		t.Fatal("replacement candidates did not exclude the current responder")
	}
	command := map[string]any{"responder_id": caseString(list.Items[0], "responder_id"), "reason": "DEMO coordinator confirmed shift change"}
	key := newID(t)
	wantError(t, f.admin.staffLifecycleCommand(path+"/assign", command, staff, key, before.version), http.StatusConflict, "CASE_ALREADY_ASSIGNED")
	f.assertLifecycleFacts(t, item.ID, before)
	command["replace_active_assignment"] = true
	t.Run("failed award notice restores the previous assignment and access", func(t *testing.T) {
		f.failAssignmentOutbox(t, "assigned")
		reply := f.admin.staffLifecycleCommand(path+"/assign", command, staff, key, before.version)
		wantError(t, reply, http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		f.assertLifecycleFacts(t, item.ID, before)
		got := assertPrivateAssignmentResponse(t, f.api(http.MethodGet, path, nil, previous.access, ""), item, previous.id, before.version)
		if got != previousAssignment {
			t.Fatal("failed replacement changed the active grant")
		}
		assertSafeAssignmentResponse(t, f.api(http.MethodGet, path, nil, replacement.access, ""), item, "accepted")
	})
	// Retry with the exact same key after removing the failing trigger.
	reply := f.admin.staffLifecycleCommand(path+"/assign", command, staff, key, before.version)
	assertCaseNoStore(t, reply)
	assigned := decode[caseObject](t, reply, http.StatusOK)
	if caseString(assigned, "status") != "accepted" || string(assigned["version"]) != strconv.Itoa(before.version+1) {
		t.Fatal("staff replacement did not make a single assignment revision")
	}
	assertSafeAssignmentResponse(t, f.api(http.MethodGet, path, nil, previous.access, ""), item, "accepted")
	newAssignment := assertPrivateAssignmentResponse(t, f.api(http.MethodGet, path, nil, replacement.access, ""), item, replacement.id, before.version+1)
	after := f.readLifecycleFacts(t, item.ID)
	if newAssignment == previousAssignment || after.status != "accepted" || after.version != before.version+1 ||
		after.dispatch != before.dispatch || after.activeAssignments != 1 || after.activeAssignment != newAssignment ||
		after.events != before.events+2 || after.jobs != before.jobs+2 {
		t.Fatal("staff replacement changed the dispatch cycle or retained the former grant")
	}
	var eventsLinked, dispatchSkipped bool
	if err := f.db.QueryRow(f.ctx, `
		WITH recent AS (
		    SELECT id, type, assignment_id, actor_id FROM public.case_events WHERE case_id = $1 ORDER BY sequence DESC LIMIT 2
		)
		SELECT count(*) = 2 AND bool_and(actor_id IS NOT DISTINCT FROM $4) AND count(*) FILTER (WHERE
		    (type = 'assignment_released' AND assignment_id = $2) OR (type = 'assigned' AND assignment_id = $3)) = 2,
		    NOT EXISTS (SELECT 1 FROM public.outbox_jobs WHERE event_id IN (SELECT id FROM recent) AND kind = 'evaluate_case_dispatch')
		FROM recent
	`, item.ID, previousAssignment, newAssignment, staffID).Scan(&eventsLinked, &dispatchSkipped); err != nil || !eventsLinked || !dispatchSkipped {
		t.Fatal("staff replacement did not link both events to their grants or enqueued intermediate dispatch")
	}
	return newAssignment
}

type staffLifecyclePair struct {
	Source caseObject `json:"source"`
	Target caseObject `json:"target"`
}

func (f staffAuthFixture) staffLifecycleCommand(path string, body any, staff staffCredentials, key string, version int) response {
	headers := http.Header{}
	headers.Set("Origin", f.origin)
	headers.Set("Cookie", staff.cookie.Name+"="+staff.cookie.Value)
	headers.Set("X-CSRF-Token", staff.csrf)
	headers.Set("Idempotency-Key", key)
	headers.Set("If-Match", strconv.Quote(strconv.Itoa(version)))
	return f.request(http.MethodPost, staffAPIURL+path, body, headers)
}
