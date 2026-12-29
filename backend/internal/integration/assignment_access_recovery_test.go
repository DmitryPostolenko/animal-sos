package integration

import (
	"fmt"
	"net/http"
	"os"
	"testing"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

func testAssignmentAccessRecovery(t *testing.T) {
	f := newCaseTestFixture(t, true)
	admin := staffAuthFixture{fixture: f.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN")}
	email, reviewer := admin.staffAccount(t)
	f.exec(t, "INSERT INTO public.staff_grants(account_id,role) VALUES ($1,'admin')", reviewer)
	staff, factor, _ := admin.enrollStaff(t, email, reviewer)
	admin.regionalStepUp(t, staff, factor)

	ordinary, _ := f.ordinaryAssignment(t)
	approved := f.assignedChat(t)
	location := ordinary.publication.Location
	application := responderApplication{
		DisplayName: "DEMO Volunteer", OrganizationName: "DEMO Team", Contact: responderContact{Type: "email", Value: responderTestContact},
		RegionID: f.regionID, Center: geo.Point{Lat: location.Lat, Lon: location.Lon}, Radius: 2000, AnimalTypes: []string{"dog"},
		RequestedCapabilities: []string{"basic_assistance"}, Availability: "available",
	}
	pending := decode[responderProfile](t, f.api(http.MethodPost, responderApplicationPath, application,
		ordinary.assignee.access, newID(t)), http.StatusCreated)
	if pending.Status != "pending_review" || pending.Proposal == nil {
		t.Fatal("ordinary volunteer did not submit an area for review")
	}

	// Both cases remain restricted. Restoring coverage only makes the
	// already approved volunteer eligible to resume the same assignment.
	volunteerHold := ordinary.restrictForAccessRecovery(t, admin, staff)
	coverage := func(enabled bool, key string) response {
		return admin.staff(http.MethodPatch, "/regions/"+f.regionID, map[string]any{
			"enabled": enabled, "reason": regionalFixtureReason,
		}, staff, key)
	}
	coverage(false, newID(t)).want(t, http.StatusOK)
	coverageHold := approved.restrictForAccessRecovery(t, admin, staff)
	regionKey := newID(t)
	t.Run("activation audit failure restores both holds", func(t *testing.T) {
		coverageHold.failRecoveryAudit(t)
		wantError(t, coverage(true, regionKey), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		coverageHold.assertAccess(t, false)
		volunteerHold.assertAccess(t, false)
		admin.assertRegionalAudit(t, staff, "region", f.regionID, f.regionID, 1)
	})
	for range 2 {
		coverage(true, regionKey).want(t, http.StatusOK)
		coverageHold.assertAccess(t, true)
		volunteerHold.assertAccess(t, false)
	}
	admin.assertRegionalAudit(t, staff, "region", f.regionID, f.regionID, 2)

	decision := responderReview{
		Outcome: "approved", Capabilities: []string{"basic_assistance"},
		AreaID: pending.Proposal.ID, Reason: "DEMO approve compatible area",
	}
	reviewKey := newID(t)
	review := func() response {
		return admin.staff(http.MethodPost, "/responders/"+ordinary.assignee.id+"/review", decision, staff, reviewKey)
	}
	t.Run("verification audit failure rolls back the grant and hold retirement", func(t *testing.T) {
		volunteerHold.failRecoveryAudit(t)
		wantError(t, review(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		volunteerHold.assertAccess(t, false)
		coverageHold.assertAccess(t, true)
		f.assertAssignmentReviewWrites(t, ordinary.assignee.id, reviewer, 0)
	})
	for range 2 {
		result := decode[responderReviewResult](t, review(), http.StatusOK)
		if result.Responder.Status != "approved" || result.Responder.Proposal != nil {
			t.Fatal("review did not approve the current area")
		}
		volunteerHold.assertAccess(t, true)
		coverageHold.assertAccess(t, true)
	}
	f.assertAssignmentReviewWrites(t, ordinary.assignee.id, reviewer, 1)
}

type heldCoordination struct {
	caseMessageFixture
	task   string
	before taskResolutionEffects
}

func (chat caseMessageFixture) restrictForAccessRecovery(t *testing.T, admin staffAuthFixture, staff staffCredentials) heldCoordination {
	t.Helper()
	body := map[string]string{"action": "restrict", "reason": "DEMO review current assignment access"}
	admin.staffLifecycleCommand(chat.path+"/moderation", body, staff, newID(t), 2).want(t, http.StatusOK)
	h := heldCoordination{caseMessageFixture: chat}
	if err := chat.db.QueryRow(chat.ctx, `SELECT id FROM public.operator_tasks
		WHERE case_id=$1 AND kind='assignment_hold' AND resolved_at IS NULL`, chat.item.ID).Scan(&h.task); err != nil {
		t.Fatal("restricted assignment without a grant did not open a hold")
	}
	h.before = chat.readTaskResolutionEffects(t, h.task)
	h.assertAccess(t, false)
	return h
}

func (h *heldCoordination) assertAccess(t *testing.T, restored bool) {
	t.Helper()
	current := h.readTaskResolutionEffects(t, h.task)
	if restored && h.before.resolvedAt == "" {
		// Once resolved, later replays must preserve the first resolution time.
		h.before.resolvedAt = current.resolvedAt
	}
	state := h.readCaseVisibilityEffects(t, h.item.ID)
	if current != h.before || (current.resolvedAt != "") != restored || state.assignment != h.assignment ||
		state.Status != "accepted" || state.Visibility != "restricted" || state.Version != 3 ||
		h.operatorTaskCount(t, h.item.ID, "assignment_hold") != 1 {
		t.Fatal("recovery must change only the original hold while retaining the restricted assignment")
	}
	detail := h.api(http.MethodGet, h.path, nil, h.assignee.access, "")
	if !restored {
		h.assertReporterReview(t, h.item.ID, h.reporter.access, "assigned", "assignment_hold")
		wantError(t, detail, http.StatusNotFound, "NOT_FOUND")
		wantError(t, h.list(h.assignee, ""), http.StatusNotFound, "NOT_FOUND")
		return
	}
	h.assertReporterReview(t, h.item.ID, h.reporter.access, "assigned", "")
	if assertPrivateAssignmentResponse(t, detail, h.item, h.assignee.id, 3) != h.assignment {
		t.Fatal("restored access points to a different assignment")
	}
	assertMessagePage(t, h.list(h.assignee, ""))
}

func (h heldCoordination) failRecoveryAudit(t *testing.T) {
	t.Helper()
	h.caseDDL(t, `CREATE FUNCTION public.demo_fail_hold_recovery_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.operator_tasks t
				JOIN public.case_assignments a ON a.case_id=t.case_id AND a.ended_at IS NULL
				JOIN public.responder_case_matches m ON m.case_id=a.case_id AND m.responder_id=a.responder_id
				WHERE t.id=TG_ARGV[0]::uuid AND t.resolved_at IS NOT NULL AND t.region_id=NEW.region_id
			) THEN
				RAISE EXCEPTION 'DEMO late audit failure after assignment access returned';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { h.caseDDL(t, "DROP FUNCTION public.demo_fail_hold_recovery_audit()") })
	h.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_fail_hold_recovery_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN ((NEW.action='change_config' AND NEW.target_type='region' AND NEW.target_id='%s'::uuid)
			OR (NEW.action='change_status' AND NEW.target_type='responder' AND NEW.target_id='%s'::uuid))
		EXECUTE FUNCTION public.demo_fail_hold_recovery_audit('%s')`, h.regionID, h.assignee.id, h.task))
	t.Cleanup(func() { h.caseDDL(t, "DROP TRIGGER demo_fail_hold_recovery_audit ON public.staff_audit_events") })
}
