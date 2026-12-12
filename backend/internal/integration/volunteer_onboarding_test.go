package integration

import (
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"testing"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

const pilotOnboardingPath = "/me/pilot-onboarding"

func TestVolunteerOnboardingIntegration(t *testing.T) {
	if os.Getenv("ASOS_RESPONDER_VERIFICATION") != "1" {
		t.Skip("requires the isolated Compose admin, API, PostGIS and Mailpit services")
	}
	cases := newCaseTestFixture(t, true)
	f := responderTestFixture{caseTestFixture: cases, admin: staffAuthFixture{
		fixture: cases.fixture, origin: os.Getenv("STAFF_ADMIN_ORIGIN"),
	}}
	reporter, first, second := f.mobileActor(t), f.mobileActor(t), f.mobileActor(t)
	point := geo.Point{Lat: -37.42, Lon: -144.01}
	standard := func(animal, situation string, observations []string) publishedCase {
		command := f.publication(t)
		command.Animal, command.Situation, command.Observations = animal, situation, observations
		command.Urgency = "standard"
		command.Location.Lat, command.Location.Lon = point.Lat, point.Lon
		return f.assertPublished(t, f.createCase(command, reporter.access, newID(t)), reporter.id, command)
	}
	ordinary := standard("dog", "injured", []string{"visible_injury"})
	wildlife := standard("bird", "injured", []string{"visible_injury"})
	dangerous := standard("dog", "road_accident", []string{"near_traffic"})
	unknown := standard("cat", "ill", []string{"unknown"})

	reportOnly := map[string]string{"usage_intent": "request_help"}
	f.api(http.MethodPost, pilotOnboardingPath, reportOnly, reporter.access, newID(t)).want(t, http.StatusOK)
	claim := func(caseID string, actor responderActor) response {
		return f.assignmentCommand("/cases/"+caseID+"/claim", nil, actor.access, newID(t), 1)
	}
	wantError(t, claim(ordinary.ID, reporter), http.StatusForbidden, "ACCESS_DENIED")
	for i, actor := range []responderActor{first, second} {
		intent := []string{"offer_help", "both"}[i]
		body := map[string]any{
			"usage_intent": intent, "region_id": f.regionID, "area_center": point, "radius_m": 2000,
			"availability": "available",
		}
		key := newID(t)
		wantError(t, f.api(http.MethodPost, pilotOnboardingPath, body, "", key), http.StatusUnauthorized, "AUTH_REQUIRED")
		body["approved_capabilities"] = []string{"wildlife_handling"}
		wantError(t, f.api(http.MethodPost, pilotOnboardingPath, body, actor.access, key), http.StatusBadRequest, "VALIDATION_FAILED")
		delete(body, "approved_capabilities")
		body["area_center"] = geo.Point{Lat: 0, Lon: 0}
		wantError(t, f.api(http.MethodPost, pilotOnboardingPath, body, actor.access, key), http.StatusBadRequest, "OUTSIDE_SERVICE_AREA")
		body["area_center"] = point
		for range 2 {
			p := decode[struct {
				responderProfile
				OrdinaryAccess bool `json:"ordinary_access"`
			}](t, f.api(http.MethodPost, pilotOnboardingPath, body, actor.access, key), http.StatusOK)
			if p.Status != "not_applied" || !p.OrdinaryAccess || p.Center == nil ||
				p.Contact != nil || len(p.Requested) != 0 || len(p.Approved) != 0 {
				t.Fatal("expected ordinary access without a manual application or specialist grants")
			}
		}
		wantError(t, f.api(http.MethodPost, pilotOnboardingPath, reportOnly, actor.access, key), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
		me := decode[struct {
			UsageIntent         string `json:"usage_intent"`
			HasResponderProfile bool   `json:"has_responder_profile"`
		}](t, f.api(http.MethodGet, "/me", nil, actor.access, ""), http.StatusOK)
		if me.UsageIntent != intent || !me.HasResponderProfile {
			t.Fatal("onboarding intent or profile did not survive another request")
		}
		listed := f.assertEligibleRespondersCases(t, actor.access, ordinary.ID)[ordinary.ID]
		var distance *int
		if err := json.Unmarshal(listed["approximate_distance_m"], &distance); err != nil {
			t.Fatal("eligible list did not return a public distance")
		}
		detail := f.api(http.MethodGet, "/cases/"+ordinary.ID, nil, actor.access, "")
		assertCaseNoStore(t, detail)
		assertPreacceptResponderCase(t, decode[caseObject](t, detail, http.StatusOK), ordinary, distance)
		wantError(t, f.api(http.MethodGet, "/cases/"+ordinary.ID+"/messages", nil, actor.access, ""), http.StatusNotFound, "NOT_FOUND")
		for _, restricted := range []publishedCase{wildlife, dangerous, unknown} {
			wantError(t, claim(restricted.ID, actor), http.StatusForbidden, "ACCESS_DENIED")
		}
	}

	var replies [2]response
	var group sync.WaitGroup
	start := make(chan struct{})
	actors := [2]responderActor{first, second}
	for i, actor := range actors {
		group.Go(func() {
			<-start
			replies[i] = claim(ordinary.ID, actor)
		})
	}
	close(start)
	group.Wait()
	var winner responderActor
	for i, reply := range replies {
		if reply.status == http.StatusOK {
			if winner.id != "" {
				t.Fatal("more than one ordinary volunteer accepted a case")
			}
			winner = actors[i]
			assertPrivateAssignmentResponse(t, reply, ordinary, winner.id, 2)
		} else {
			wantError(t, reply, http.StatusConflict, "CASE_ALREADY_ASSIGNED")
		}
	}
	if winner.id == "" {
		t.Fatal("ordinary signup produced no claim winner")
	}
	f.api(http.MethodGet, "/cases/"+ordinary.ID+"/messages", nil, winner.access, "").want(t, http.StatusOK)

	apply := responderApplication{
		DisplayName: "DEMO Specialist", OrganizationName: "DEMO Rescue Group", Contact: responderContact{Type: "email", Value: responderTestContact},
		RegionID: f.regionID, Center: point, Radius: 2000, AnimalTypes: []string{"bird"},
		RequestedCapabilities: []string{"wildlife_handling"}, Availability: "available",
	}
	pending := decode[responderProfile](t, f.api(http.MethodPost, responderApplicationPath, apply, winner.access, newID(t)), http.StatusCreated)
	if pending.Status != "pending_review" || pending.Proposal == nil || pending.Center == nil {
		t.Fatal("specialist application did not preserve the existing ordinary area")
	}
	assertPrivateAssignmentResponse(t, f.api(http.MethodGet, "/cases/"+ordinary.ID, nil, winner.access, ""), ordinary, winner.id, 2)
	wantError(t, claim(wildlife.ID, winner), http.StatusForbidden, "ACCESS_DENIED")

	email, reviewerID := f.admin.staffAccount(t)
	f.grantResponderReviewer(t, reviewerID)
	staff, factor, _ := f.admin.enrollStaff(t, email, reviewerID)
	f.admin.regionalStepUp(t, staff, factor)
	decision := responderReview{
		Outcome: "approved", Capabilities: []string{"wildlife_handling"},
		AreaID: pending.Proposal.ID, Reason: "DEMO reviewed wildlife handling",
	}
	f.admin.staff(http.MethodPost, "/responders/"+winner.id+"/review", decision, staff, newID(t)).want(t, http.StatusOK)
	f.assertEligibleRespondersCases(t, winner.access, wildlife.ID)

	f.api(http.MethodPost, pilotOnboardingPath, reportOnly, winner.access, newID(t)).want(t, http.StatusOK)
	f.assertEligibleRespondersCases(t, winner.access)
	wantError(t, claim(wildlife.ID, winner), http.StatusForbidden, "ACCESS_DENIED")
	assertPrivateAssignmentResponse(t, f.api(http.MethodGet, "/cases/"+ordinary.ID, nil, winner.access, ""), ordinary, winner.id, 2)

	f.api(http.MethodPost, pilotOnboardingPath, map[string]string{
		"usage_intent": "both", "availability": "available",
	}, winner.access, newID(t)).want(t, http.StatusOK)
	assertPrivateAssignmentResponse(t, claim(wildlife.ID, winner), wildlife, winner.id, 2)

	// The other ordinary volunteer has no specialist application to review.
	replacement := first
	if winner.id == first.id {
		replacement = second
	}
	wantError(t, f.admin.staff(http.MethodGet, "/responders/"+replacement.id, nil, staff, ""), http.StatusNotFound, "NOT_FOUND")
	assignment := map[string]string{"responder_id": replacement.id, "reason": "DEMO regional coordination"}
	wantError(t, f.admin.staffLifecycleCommand("/cases/"+dangerous.ID+"/assign", assignment, staff, newID(t), 1), http.StatusForbidden, "ACCESS_DENIED")
	originalID := f.readLifecycleFacts(t, ordinary.ID).activeAssignment
	f.testStaffReplacement(t, staff, reviewerID, ordinary, winner, replacement, originalID)
	t.Run("staff find a late specialist from the open handoff", func(t *testing.T) {
		f.testCandidateHandoff(t, staff, wildlife, winner, apply)
	})
}
