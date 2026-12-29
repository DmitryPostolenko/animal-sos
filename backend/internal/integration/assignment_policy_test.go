package integration

import (
	"net/http"
	"os"
	"reflect"
	"strconv"
	"testing"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

func TestCaseAssignmentPolicyIntegration(t *testing.T) {
	if os.Getenv("ASOS_CASE_ASSIGNMENT") != "1" {
		t.Skip("requires the isolated Compose admin, API, PostGIS and Mailpit services")
	}
	cases := newCaseTestFixture(t, true)
	t.Run("reporter edits and consent use the current assignment", cases.testAssignedReporterEdits)
	f := responderTestFixture{caseTestFixture: cases, admin: staffAuthFixture{
		fixture: cases.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN"),
	}}
	if f.admin.origin == "" {
		t.Fatal("STAFF_ADMIN_ORIGIN is required")
	}
	t.Run("scoped staff review releases incompatible assignments atomically", f.testAssignmentAreaReview)
}

func (f caseTestFixture) testAssignedReporterEdits(t *testing.T) {
	reporter, ownerAccess := f.reporter(t)
	body := f.publication(t)
	published := f.assertPublished(t, f.createCase(body, ownerAccess, newID(t)), reporter, body)
	path := "/cases/" + published.ID
	witness, witnessAccess := f.reporter(t)
	observation := witnessObservation{
		Observations: []string{}, ObservedAt: body.ObservedAt, PrivateNote: "DEMO witness update",
	}
	assertWitnessReceipt(t, f.api(http.MethodPost, path+"/observations", observation, witnessAccess, newID(t)), published.ID)
	f.assertFollowUpFacts(t, published.ID, witness, followUpFacts{
		Source: "observation", Observations: 1, PrivateEvents: 1, ObservationKeys: 1,
	})
	assignee := f.newAssignmentResponder(t, body.Location)
	assignmentID := assertPrivateAssignmentResponse(t,
		f.assignmentCommand(path+"/claim", nil, assignee.access, newID(t), 1), published, assignee.id, 2)
	patch := func(fields any, key string, version int) response {
		return f.patchCase(path, fields, ownerAccess, key, strconv.Quote(strconv.Itoa(version)))
	}
	read := func(access string) publishedCase {
		return decode[publishedCase](t, f.api(http.MethodGet, path, nil, access, ""), http.StatusOK)
	}
	const phone = "+12025550123"
	contact := func(sharing bool, assignment string) map[string]any {
		fields := map[string]any{"phone": phone, "share_with_assignee": sharing}
		if assignment != "" {
			fields["assignment_id"] = assignment
		}
		return map[string]any{"contact_sharing": fields}
	}
	assertPhone := func(access, expected string) {
		t.Helper()
		value := read(access).ReporterPhone
		if (expected == "" && value != nil) || (expected != "" && (value == nil || *value != expected)) {
			t.Fatal("case phone disclosure disagreed with the current consent")
		}
	}
	beforeCase, beforeFacts := read(ownerAccess), f.readCaseUpdateFacts(t, published.ID)
	wantError(t, patch(map[string]string{"animal_type": "cat"}, newID(t), 2), http.StatusBadRequest, "VALIDATION_FAILED")
	outsideRadius := body.Location
	outsideRadius.Lon += 0.1
	move := contact(true, assignmentID)
	move["location"] = outsideRadius
	moveKey := newID(t)
	wantError(t, patch(move, moveKey, 2), http.StatusConflict, "CASE_REASSIGNMENT_REQUIRED")
	if !reflect.DeepEqual(read(ownerAccess), beforeCase) || f.readCaseUpdateFacts(t, published.ID) != beforeFacts {
		t.Fatal("a rejected edit changed case fields, version, events, jobs or idempotency records")
	}

	compatible := body.Location
	compatible.Lon += 0.008
	updated := decode[publishedCase](t, patch(map[string]any{"location": compatible}, moveKey, 2), http.StatusOK)
	if updated.Version != 3 || updated.Status != "accepted" || updated.Location == nil || *updated.Location != compatible ||
		!reflect.DeepEqual(read(assignee.access).Location, updated.Location) {
		t.Fatal("a compatible edit did not reach the current assignee with the correct version")
	}
	assertPhone(assignee.access, "")
	grant := contact(true, assignmentID)
	grantKey := newID(t)
	patch(grant, grantKey, 3).want(t, http.StatusOK)
	assertPhone(assignee.access, phone)
	assertPhone(witnessAccess, "")
	beforeFacts = f.readCaseUpdateFacts(t, published.ID)
	wantError(t, patch(contact(true, newID(t)), newID(t), 4), http.StatusConflict, "CASE_ASSIGNMENT_CHANGED")
	assertPhone(assignee.access, phone)
	if f.readCaseUpdateFacts(t, published.ID) != beforeFacts {
		t.Fatal("a mismatched assignment changed prior consent or case state")
	}
	patch(contact(false, ""), newID(t), 4).want(t, http.StatusOK)
	assertPhone(assignee.access, "")
	assertPhone(ownerAccess, phone)
	patch(grant, newID(t), 5).want(t, http.StatusOK)

	f.assignmentCommand(path+"/release", map[string]string{"reason": "DEMO shift ended"}, assignee.access, newID(t), 6).want(t, http.StatusOK)
	replacement := f.newAssignmentResponder(t, compatible)
	assertPrivateAssignmentResponse(t,
		f.assignmentCommand(path+"/claim", nil, replacement.access, newID(t), 7), updated, replacement.id, 8)
	patch(grant, grantKey, 3).want(t, http.StatusOK)
	wantError(t, patch(grant, newID(t), 8), http.StatusConflict, "CASE_ASSIGNMENT_CHANGED")
	var notices, handoffs int
	err := f.db.QueryRow(f.ctx, `SELECT count(*) FILTER (WHERE kind='voluntary_release'),
        count(*) FILTER (WHERE kind='assignment_handoff') FROM public.operator_tasks WHERE case_id=$1 AND resolved_at IS NULL`, published.ID).Scan(&notices, &handoffs)
	if err != nil || notices != 1 || handoffs != 0 {
		t.Fatal("a replacement should leave just the original release notice", err)
	}
	assertPhone(replacement.access, "")
	assertPhone(ownerAccess, phone)
}

func (f responderTestFixture) testAssignmentAreaReview(t *testing.T) {
	reviewerEmail, reviewerID := f.admin.staffAccount(t)
	f.grantResponderReviewer(t, reviewerID)
	reviewer, factor, _ := f.admin.enrollStaff(t, reviewerEmail, reviewerID)
	f.admin.regionalStepUp(t, reviewer, factor)
	location := f.publication(t).Location
	center := geo.Point{Lat: location.Lat, Lon: location.Lon}
	assignee := f.newAssignmentResponder(t, location)
	reporter := f.mobileActor(t)
	offsets := []float64{0.007, 0.035, 0.042}
	cases := make([]publishedCase, len(offsets))
	active := make([]assignmentFacts, len(offsets))
	for i, offset := range offsets {
		point := geo.Point{Lat: center.Lat, Lon: center.Lon + offset}
		cases[i] = f.publishResponderCase(t, reporter, "dog", point, "injured")
		claimed := f.assignmentCommand("/cases/"+cases[i].ID+"/claim", nil, assignee.access, newID(t), 1)
		active[i] = assignmentFacts{
			Status: "accepted", AssignmentID: assertPrivateAssignmentResponse(t, claimed, cases[i], assignee.id, 2),
			ResponderID: assignee.id, Version: 2, DispatchGeneration: 1,
			Assignments: 1, Events: 2, Jobs: 2, ClaimEvents: 1, ClaimJobs: 1, ClaimKeys: 1,
		}
	}
	const radius = 1500
	proposal := decode[responderProfile](t, f.api(http.MethodPatch, responderProfilePath,
		map[string]any{"area_center": center, "radius_m": radius, "availability": "paused"}, assignee.access, newID(t)), http.StatusOK)
	if proposal.Proposal == nil || proposal.Proposal.ID == "" {
		t.Fatal("missing the responder's smaller area proposal")
	}
	for i, item := range cases {
		f.assertAssignmentFacts(t, item.ID, active[i])
	}
	approval := responderReview{
		Outcome: "approved", Capabilities: []string{"basic_assistance"}, AreaID: proposal.Proposal.ID,
		Reason: "DEMO confirm smaller approved area",
	}
	key := newID(t)
	review := func() response {
		return f.admin.staff(http.MethodPost, "/responders/"+assignee.id+"/review", approval, reviewer, key)
	}
	assertRolledBack := func(t *testing.T) {
		t.Helper()
		wantError(t, review(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if current := f.ownResponderProfile(t, assignee.access); !reflect.DeepEqual(current, proposal) {
			t.Fatal("a failed release kept the new approval or consumed the proposal")
		}
		for i, item := range cases {
			f.assertAssignmentFacts(t, item.ID, active[i])
			f.assertEligibilityHandoff(t, item.ID, active[i].AssignmentID, 0, false)
		}
		f.assertAssignmentReviewWrites(t, assignee.id, reviewerID, 0)
	}
	t.Run("outbox failure rolls back the review and all assignments", func(t *testing.T) {
		f.failAssignmentOutbox(t, "assignment_released")
		assertRolledBack(t)
	})
	t.Run("operator queue failure rolls back the review and all assignments", func(t *testing.T) {
		f.caseDDL(t, `ALTER TABLE public.operator_tasks ADD CONSTRAINT demo_reject_handoff
			CHECK (kind <> 'assignment_handoff') NOT VALID`)
		t.Cleanup(func() { f.caseDDL(t, "ALTER TABLE public.operator_tasks DROP CONSTRAINT demo_reject_handoff") })
		assertRolledBack(t)
	})
	t.Run("late audit failure rolls back the profile releases inbox and receipt", func(t *testing.T) {
		snapshot := func() string {
			return (caseMessageFixture{caseTestFixture: f.caseTestFixture}).erasurePushSnapshot(t, `SELECT jsonb_build_array(
				(SELECT jsonb_build_array(to_jsonb(p),p.xmin::text) FROM public.responder_profiles p WHERE user_id=$1),
				(SELECT jsonb_agg(jsonb_build_array(to_jsonb(c),c.xmin::text) ORDER BY id) FROM public.cases c WHERE id=ANY($2::uuid[])),
				(SELECT jsonb_agg(jsonb_build_array(to_jsonb(a),a.xmin::text) ORDER BY id)
					FROM public.case_assignments a WHERE case_id=ANY($2::uuid[])),
				(SELECT jsonb_agg(jsonb_build_array(to_jsonb(e),e.xmin::text) ORDER BY id)
					FROM public.case_events e WHERE case_id=ANY($2::uuid[])),
				(SELECT jsonb_agg(jsonb_build_array(to_jsonb(j),j.xmin::text) ORDER BY j.id)
					FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id WHERE e.case_id=ANY($2::uuid[])))::text`,
				assignee.id, []string{cases[0].ID, cases[1].ID, cases[2].ID})
		}
		before := snapshot()
		f.failLateAssignmentReviewAudit(t)
		assertRolledBack(t)
		if snapshot() != before {
			t.Fatal("late rejected Staff review did not restore original profile, case, assignment, event and outbox tuples")
		}
		t.Log("Staff review rollback kept the original Participants and Rescue tuple versions")
	})
	first, retry := race(review)
	decision := decode[responderReviewResult](t, first, http.StatusOK)
	if decision.Responder.Radius == nil || *decision.Responder.Radius != radius || decision.Responder.Proposal != nil ||
		decision.Responder.Availability != "paused" {
		t.Fatal("review did not consume the approved area proposal and preserve pause")
	}
	replay := decode[responderReviewResult](t, retry, http.StatusOK)
	if decision.Review.ID == "" || decision.Review.ReviewedAt.IsZero() || !reflect.DeepEqual(replay.Review, decision.Review) {
		t.Fatal("review replay did not return the same decision and original timestamp")
	}
	f.assertAssignmentReviewWrites(t, assignee.id, reviewerID, 1)
	for i, item := range cases {
		want := active[i]
		detail := f.api(http.MethodGet, "/cases/"+item.ID, nil, assignee.access, "")
		if i == 0 {
			if assertPrivateAssignmentResponse(t, detail, item, assignee.id, want.Version) != want.AssignmentID {
				t.Fatal("review changed the compatible paused assignment")
			}
			f.assertEligibilityHandoff(t, item.ID, want.AssignmentID, 0, false)
		} else {
			want.Status, want.AssignmentID, want.ResponderID, want.EndReason = "open", "", "", "eligibility_changed"
			want.Version++
			want.DispatchGeneration++
			want.Events++
			want.Jobs += 3
			want.ReleaseEvents, want.ReleaseJobs = 1, 2
			f.assertEligibilityHandoff(t, item.ID, active[i].AssignmentID, 1, false)
			assertSafeAssignmentResponse(t, detail, item, "open")
		}
		f.assertAssignmentFacts(t, item.ID, want)
	}

	// A voluntary release can use the same words as the staff decision.
	f.assignmentCommand("/cases/"+cases[0].ID+"/release", map[string]string{"reason": "eligibility_changed"},
		assignee.access, newID(t), active[0].Version).want(t, http.StatusOK)
	f.assertEligibilityHandoff(t, cases[0].ID, active[0].AssignmentID, 0, false)

	// Suspending an approved volunteer also hands off an assignment in their approved area.
	f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "available"}, assignee.access, newID(t)).want(t, http.StatusOK)
	claimed := f.assignmentCommand("/cases/"+cases[0].ID+"/claim", nil, assignee.access, newID(t), active[0].Version+1)
	reclaimedID := assertPrivateAssignmentResponse(t, claimed, cases[0], assignee.id, active[0].Version+2)
	suspension := responderReview{Outcome: "suspended", Reason: "DEMO verification suspended"}
	suspendKey := newID(t)
	f.admin.staff(http.MethodPost, "/responders/"+assignee.id+"/review", suspension, reviewer, suspendKey).want(t, http.StatusOK)
	f.admin.staff(http.MethodPost, "/responders/"+assignee.id+"/review", suspension, reviewer, suspendKey).want(t, http.StatusOK)
	f.assertEligibilityHandoff(t, cases[0].ID, reclaimedID, 1, false)

	replacement := f.newAssignmentResponder(t, location)
	f.assignmentCommand("/cases/"+cases[1].ID+"/claim", nil, replacement.access, newID(t), active[1].Version+1).want(t, http.StatusOK)
	f.assertEligibilityHandoff(t, cases[1].ID, active[1].AssignmentID, 1, true)
	f.assertEligibilityHandoff(t, cases[2].ID, active[2].AssignmentID, 1, false)
}

func (f caseTestFixture) assertAssignmentReviewWrites(t *testing.T, applicant, reviewer string, want int) {
	t.Helper()
	var reviews, notices, matchingNotices, receipts, matchingReceipts, audits int
	err := f.db.QueryRow(f.ctx, `
		WITH reviews AS (SELECT * FROM public.responder_reviews WHERE responder_id=$1)
		SELECT (SELECT count(*) FROM reviews),
		       (SELECT count(*) FROM public.in_app_notifications WHERE recipient_id=$1 AND type='responder_verification_decided'),
		       (SELECT count(*) FROM public.in_app_notifications n JOIN reviews r ON n.event_id=r.id
		        WHERE n.recipient_id=r.responder_id AND n.created_at=r.reviewed_at AND n.channel='in_app'
		          AND n.type='responder_verification_decided' AND n.case_id IS NULL AND n.assignment_id IS NULL),
		       (SELECT count(*) FROM public.staff_directory_requests WHERE actor_id=$2 AND operation='review_responder'),
		       (SELECT count(*) FROM public.staff_directory_requests q JOIN reviews r ON q.result_id=r.id
		        WHERE q.actor_id=$2 AND q.operation='review_responder'),
		       (SELECT count(*) FROM public.staff_audit_events WHERE target_id=$1 AND actor_id=$2
		          AND action='change_status' AND target_type='responder' AND reason='Responder verification outcome: approved')
	`, applicant, reviewer).Scan(&reviews, &notices, &matchingNotices, &receipts, &matchingReceipts, &audits)
	if err != nil || reviews != want || notices != want || matchingNotices != want || receipts != want || matchingReceipts != want || audits != want {
		t.Fatalf("expected %d matching review, notice, receipt and audit writes; got %d reviews, %d notices (%d matched), %d receipts (%d matched), %d audits; error: %v",
			want, reviews, notices, matchingNotices, receipts, matchingReceipts, audits, err)
	}
}

func (f caseTestFixture) failLateAssignmentReviewAudit(t *testing.T) {
	t.Helper()
	// Fail only if the earlier writes are visible in this transaction. A
	// premature audit, missing notice or partial release cannot pass the test.
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_assignment_review_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.responder_reviews r JOIN public.responder_profiles p ON p.user_id=r.responder_id
				JOIN public.in_app_notifications n ON n.event_id=r.id AND n.recipient_id=r.responder_id
				JOIN public.staff_directory_requests q ON q.result_id=r.id AND q.actor_id=r.reviewer_id
				WHERE r.responder_id=NEW.target_id AND r.reviewer_id=NEW.actor_id AND r.outcome='approved'
				  AND n.type='responder_verification_decided' AND n.created_at=r.reviewed_at AND n.channel='in_app'
				  AND q.operation='review_responder'
				  AND p.verification_status='approved' AND p.availability='paused' AND p.radius_m=1500
				  AND p.requested_area_id IS NULL AND p.requested_area_center IS NULL AND p.requested_radius_m IS NULL
				  AND (SELECT count(*) FROM public.case_assignments active JOIN public.cases held ON held.id=active.case_id
				       WHERE active.responder_id=p.user_id AND active.ended_at IS NULL AND held.status='accepted')=1
				  AND (
					SELECT count(*) FROM public.case_assignments a JOIN public.cases c ON c.id=a.case_id
					JOIN public.case_events e ON e.case_id=c.id AND e.assignment_id=a.id AND e.type='assignment_released'
					JOIN public.operator_tasks task ON task.case_id=c.id AND task.dispatch_generation=c.dispatch_generation
					WHERE a.responder_id=p.user_id AND a.ended_at IS NOT NULL AND a.end_reason='eligibility_changed'
					  AND c.status='open' AND task.kind='assignment_handoff' AND task.resolved_at IS NULL
					  AND (SELECT count(*) FROM public.outbox_jobs j WHERE j.event_id=e.id AND (
					      j.kind='case_assignment_released' OR (j.kind='operator_eligibility_changed' AND j.status='done')
					      OR (j.kind='evaluate_case_dispatch' AND j.dispatch_generation=c.dispatch_generation)))=3
				  )=2
			) THEN
				RAISE EXCEPTION 'DEMO late assignment review audit failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_assignment_review_audit()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_assignment_review_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN (NEW.action='change_status' AND NEW.target_type='responder')
		EXECUTE FUNCTION public.demo_fail_assignment_review_audit()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_assignment_review_audit ON public.staff_audit_events") })
}

func (f caseTestFixture) assertEligibilityHandoff(t *testing.T, caseID, assignmentID string, want int, resolved bool) {
	t.Helper()
	var receipts int
	var valid bool
	err := f.db.QueryRow(f.ctx, `
		SELECT count(*), coalesce(bool_and(
		    e.type = 'assignment_released' AND e.assignment_id IS NOT DISTINCT FROM $2::uuid AND j.status = 'done'
		    AND EXISTS (
		        SELECT 1 FROM public.operator_tasks task
		        JOIN public.outbox_jobs dispatch ON dispatch.event_id = e.id AND dispatch.kind = 'evaluate_case_dispatch'
		        WHERE task.case_id = c.id AND task.kind = 'assignment_handoff' AND task.region_id = c.region_id
		        AND task.dispatch_generation = c.dispatch_generation AND dispatch.dispatch_generation = task.dispatch_generation
		        AND (task.resolved_at IS NOT NULL) = $3
		    )
		), true)
		FROM public.outbox_jobs j JOIN public.case_events e ON e.id = j.event_id JOIN public.cases c ON c.id = e.case_id
		WHERE c.id = $1 AND j.kind = 'operator_eligibility_changed'
	`, caseID, assignmentID, resolved).Scan(&receipts, &valid)
	if err != nil || receipts != want || !valid || f.operatorTaskCount(t, caseID, "assignment_handoff") != want {
		t.Fatal("unexpected eligibility handoff receipt, task scope, dispatch generation or resolution")
	}
}
