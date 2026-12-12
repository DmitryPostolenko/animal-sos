package integration

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
)

func (f staffAuthFixture) assignmentCandidates(staff staffCredentials, caseID string, version int, query string) response {
	headers := http.Header{}
	if staff.cookie != nil {
		headers.Set("Cookie", staff.cookie.Name+"="+staff.cookie.Value)
	}
	if version != 0 {
		headers.Set("If-Match", strconv.Quote(strconv.Itoa(version)))
	}
	return f.request(http.MethodGet, staffAPIURL+"/cases/"+caseID+"/assignment-candidates"+query, nil, headers)
}

func candidatePage(t *testing.T, reply response) casePage[caseObject] {
	t.Helper()
	assertCaseNoStore(t, reply)
	assertCaseFields(t, decode[caseObject](t, reply, http.StatusOK), "items", "next_cursor")
	page := decode[casePage[caseObject]](t, reply, http.StatusOK)
	if page.Items == nil {
		t.Fatal("expected an array of assignment candidates")
	}
	for _, candidate := range page.Items {
		assertCaseFields(t, candidate, "responder_id", "display_name")
		if caseString(candidate, "responder_id") == "" {
			t.Fatal("missing responder identifier in assignment candidate")
		}
	}
	return page
}

func (f responderTestFixture) testCandidateHandoff(
	t *testing.T, staff staffCredentials, wildlife publishedCase, previous responderActor, application responderApplication,
) {
	review := func(id string, decision responderReview) {
		t.Helper()
		f.admin.staff(http.MethodPost, "/responders/"+id+"/review", decision, staff, newID(t)).want(t, http.StatusOK)
	}
	suspend := responderReview{Outcome: "suspended", Reason: "DEMO specialist eligibility withdrawn"}
	old := f.readLifecycleFacts(t, wildlife.ID)
	review(previous.id, suspend)
	tasks := decode[casePage[caseObject]](t, f.admin.staff(http.MethodGet,
		"/operator-tasks?kind=assignment_handoff&state=open", nil, staff, ""), http.StatusOK)
	if len(tasks.Items) != 1 || caseString(tasks.Items[0], "case_id") != wildlife.ID {
		t.Fatal("expected the specialist's open handoff task")
	}
	id := caseString(tasks.Items[0], "case_id")
	detail := decode[caseObject](t, f.admin.staff(http.MethodGet, "/cases/"+id, nil, staff, ""), http.StatusOK)
	version, err := strconv.Atoi(string(detail["version"]))
	if err != nil || version != old.version+1 || caseString(detail, "status") != "open" {
		t.Fatal("handoff did not open the next case version")
	}
	list := func(query string) casePage[caseObject] {
		t.Helper()
		return candidatePage(t, f.admin.assignmentCandidates(staff, id, version, query))
	}
	empty := func() {
		t.Helper()
		if page := list(""); len(page.Items) != 0 || page.Next != nil {
			t.Fatal("an ordinary, paused, unapproved or suspended responder was offered for wildlife")
		}
		f.assertEligibilityHandoff(t, id, old.activeAssignment, 1, false)
	}
	empty()
	approve := func(name string) responderActor {
		t.Helper()
		actor := f.mobileActor(t)
		application.DisplayName = name
		pending := decode[responderProfile](t, f.api(http.MethodPost, responderApplicationPath, application, actor.access, newID(t)), http.StatusCreated)
		if pending.Proposal == nil {
			t.Fatal("new specialist has no proposed area")
		}
		review(actor.id, responderReview{Outcome: "approved", Capabilities: []string{"wildlife_handling"},
			AreaID: pending.Proposal.ID, Reason: "DEMO review specialist coverage"})
		return actor
	}
	first := approve("DEMO first specialist")
	f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "paused"}, first.access, newID(t)).want(t, http.StatusOK)
	empty()
	f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "available"}, first.access, newID(t)).want(t, http.StatusOK)
	late := approve("DEMO late specialist")
	page := list("?limit=1")
	if len(page.Items) != 1 || page.Next == nil {
		t.Fatal("expected two eligible specialists in separate pages")
	}
	query := "?limit=1&cursor=" + url.QueryEscape(*page.Next)
	next := list(query)
	if len(next.Items) != 1 || next.Next != nil || caseString(page.Items[0], "responder_id") >= caseString(next.Items[0], "responder_id") {
		t.Fatal("candidate pagination did not return two distinct ordered specialists")
	}
	wantError(t, f.admin.staff(http.MethodGet, "/cases/"+id+"/events"+query, nil, staff, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	selected := caseString(page.Items[0], "responder_id")
	review(selected, suspend)
	assign := func(candidate string) response {
		t.Helper()
		return f.admin.staffLifecycleCommand("/cases/"+id+"/assign", map[string]string{
			"responder_id": candidate, "reason": "DEMO staff confirmed replacement",
		}, staff, newID(t), version)
	}
	before := f.readLifecycleFacts(t, id)
	wantError(t, assign(selected), http.StatusForbidden, "ACCESS_DENIED")
	f.assertLifecycleFacts(t, id, before)
	f.assertEligibilityHandoff(t, id, old.activeAssignment, 1, false)

	refreshed := list("")
	if len(refreshed.Items) != 1 || caseString(refreshed.Items[0], "responder_id") != caseString(next.Items[0], "responder_id") {
		t.Fatal("refresh did not drop the suspended candidate")
	}
	chosen := caseString(refreshed.Items[0], "responder_id")
	replacement := first
	if chosen == late.id {
		replacement = late
	}
	if chosen != replacement.id || caseString(refreshed.Items[0], "display_name") == "" {
		t.Fatal("unexpected specialist after refreshing the list")
	}
	assign(chosen).want(t, http.StatusOK)
	f.assertEligibilityHandoff(t, id, old.activeAssignment, 1, true)
	assertPrivateAssignmentResponse(t, f.api(http.MethodGet, "/cases/"+id, nil, replacement.access, ""), wildlife, chosen, version+1)
	wantError(t, f.admin.assignmentCandidates(staff, id, version+1, query), http.StatusBadRequest, "VALIDATION_FAILED")
	var audits int
	if err := f.db.QueryRow(f.ctx, `SELECT count(*) FROM public.staff_audit_events
		WHERE target_id = $1 AND region_id = $2 AND action = 'read_private' AND reason = 'Staff assignment candidates read'`,
		id, f.regionID).Scan(&audits); err != nil || audits != 5 {
		t.Fatal("each successful candidate page should produce one scoped case audit")
	}
}
