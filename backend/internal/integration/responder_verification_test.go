package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

const (
	responderProfilePath     = "/me/responder-profile"
	responderApplicationPath = "/responders/application"
	responderEligiblePath    = "/responder/cases?scope=eligible"
	responderTestContact     = "demo-verification@example.invalid"
)

type responderTestFixture struct {
	caseTestFixture
	admin staffAuthFixture
}

type responderActor struct {
	id, email, access string
}

type responderContact struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type responderApplication struct {
	DisplayName           string           `json:"display_name"`
	OrganizationName      string           `json:"organization_name"`
	Contact               responderContact `json:"verification_contact"`
	RegionID              string           `json:"region_id"`
	Center                geo.Point        `json:"area_center"`
	Radius                int              `json:"radius_m"`
	AnimalTypes           []string         `json:"animal_types"`
	RequestedCapabilities []string         `json:"requested_capabilities"`
	Availability          string           `json:"availability"`
}

type responderArea struct {
	ID     string    `json:"id"`
	Center geo.Point `json:"area_center"`
	Radius int       `json:"radius_m"`
}

type responderProfile struct {
	ID           string            `json:"id"`
	Status       string            `json:"verification_status"`
	DisplayName  *string           `json:"display_name"`
	Organization *string           `json:"organization_name"`
	Contact      *responderContact `json:"verification_contact"`
	RegionID     *string           `json:"region_id"`
	Center       *geo.Point        `json:"area_center"`
	Radius       *int              `json:"radius_m"`
	AnimalTypes  []string          `json:"animal_types"`
	Requested    []string          `json:"requested_capabilities"`
	Approved     []string          `json:"approved_capabilities"`
	Availability string            `json:"availability"`
	Preferences  struct {
		NewCasePush bool `json:"new_case_push"`
	} `json:"notification_preferences"`
	Proposal *responderArea `json:"requested_area"`
}

type responderReview struct {
	Outcome      string   `json:"outcome"`
	Capabilities []string `json:"approved_capabilities,omitempty"`
	AreaID       string   `json:"approved_area_request_id,omitempty"`
	Reason       string   `json:"reason"`
}

type responderReviewResult struct {
	Responder responderProfile `json:"responder"`
	Review    struct {
		ID           string    `json:"id"`
		ReviewerID   string    `json:"reviewer_id"`
		ReviewedAt   time.Time `json:"reviewed_at"`
		Outcome      string    `json:"outcome"`
		Capabilities []string  `json:"approved_capabilities"`
	} `json:"review"`
}

func TestResponderVerificationIntegration(t *testing.T) {
	if os.Getenv("ASOS_RESPONDER_VERIFICATION") != "1" {
		t.Skip("requires the isolated Compose admin, API, PostGIS and Mailpit services")
	}
	cases := newCaseTestFixture(t, true)
	f := responderTestFixture{caseTestFixture: cases, admin: staffAuthFixture{
		fixture: cases.fixture,
		origin:  os.Getenv("STAFF_ADMIN_ORIGIN"),
	}}
	if f.admin.origin == "" {
		t.Fatal("STAFF_ADMIN_ORIGIN is required")
	}
	f.exec(t, `UPDATE public.service_regions SET policy_config = policy_config || '{"responder_radius_max_m":3000}' WHERE id = $1`, f.regionID)
	otherRegion := newID(t)
	f.exec(t, `
		INSERT INTO public.service_regions (id, name, polygon, enabled, timezone, locale)
		VALUES ($1, 'DEMO Neighboring Coverage', ST_MakeEnvelope(-144, -38, -143, -37, 4326), false, 'Etc/UTC', 'en')`, otherRegion)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(f.ctx), 5*time.Second)
		defer cancel()
		cleanup := f.fixture
		cleanup.ctx = ctx
		cleanup.exec(t, "UPDATE public.service_regions SET enabled = false WHERE id = $1", otherRegion)
	})

	applicant, outsider, foreign := f.mobileActor(t), f.mobileActor(t), f.mobileActor(t)
	reporter := f.mobileActor(t)
	dog := f.publishResponderCase(t, reporter, "dog", geo.Point{Lat: -37.42, Lon: -144.011}, "injured")
	initial := responderApplication{
		DisplayName: "DEMO Responder", OrganizationName: "DEMO Organization",
		Contact: responderContact{Type: "email", Value: responderTestContact}, RegionID: f.regionID,
		Center: geo.Point{Lat: -37.42, Lon: -144.013}, Radius: 1500,
		AnimalTypes:           []string{"dog", "cat", "bird", "wild_mammal", "reptile", "other", "unknown"},
		RequestedCapabilities: []string{"basic_assistance", "wildlife_handling"}, Availability: "available",
	}
	applicationKey := newID(t)
	approvedArea := responderArea{Center: geo.Point{Lat: -37.42, Lon: -144.01}, Radius: 2000}
	var staleAreaID string
	if !t.Run("validates applications and replaces a pending area through owner-only settings", func(t *testing.T) {
		f.assertPublicDog(t, dog, applicant.access)
		staleAreaID, approvedArea.ID = f.testResponderApplication(t, applicant, outsider, otherRegion, initial, approvedArea, applicationKey)
		f.assertPublicDog(t, dog, applicant.access)
	}) {
		return
	}

	f.exec(t, "UPDATE public.service_regions SET enabled = true WHERE id = $1", otherRegion)
	foreignApplication := initial
	foreignApplication.RegionID = otherRegion
	foreignApplication.Center = geo.Point{Lat: approvedArea.Center.Lat, Lon: -143.99}
	foreignApplication.Contact.Value = "demo-neighbor@example.invalid"
	f.api(http.MethodPost, responderApplicationPath, foreignApplication, foreign.access, newID(t)).want(t, http.StatusCreated)

	reviewerEmail, reviewerID := f.admin.staffAccount(t)
	grantID := f.grantResponderReviewer(t, reviewerID)
	reviewer, reviewerFactor, _ := f.admin.enrollStaff(t, reviewerEmail, reviewerID)
	f.grantResponderReviewer(t, applicant.id)
	self, selfFactor, _ := f.admin.enrollStaff(t, applicant.email, applicant.id)
	f.admin.regionalStepUp(t, self, selfFactor)

	approval := responderReview{
		Outcome: "approved", Capabilities: []string{"basic_assistance"}, AreaID: approvedArea.ID,
		Reason: "DEMO confirm basic assistance",
	}
	reviewKey := newID(t)
	if !t.Run("reviews the exact current proposal with scoped MFA and audited contact", func(t *testing.T) {
		f.testInitialResponderReview(t, applicant, foreign, reviewerID, reviewer, self, reviewerFactor, approval, staleAreaID, reviewKey)
	}) {
		return
	}

	t.Run("checks current eligibility in the list and detail projection", func(t *testing.T) {
		f.testResponderEligibility(t, applicant, outsider, foreign, reporter, dog, otherRegion, reviewer, approvedArea, initial, applicationKey)
	})

	t.Run("revokes eligibility on suspension and lets rejected applicants reapply", func(t *testing.T) {
		f.testResponderDenials(t, applicant, outsider, dog, reviewer, initial)
	})

	t.Run("checks current staff and mobile access on replay", func(t *testing.T) {
		reviewPath := "/responders/" + applicant.id + "/review"
		f.exec(t, "UPDATE public.staff_grants SET region_id = $2 WHERE id = $1", grantID, otherRegion)
		wantError(t, f.admin.staff(http.MethodPost, reviewPath, approval, reviewer, reviewKey), 404, "NOT_FOUND")
		f.exec(t, "UPDATE public.staff_grants SET region_id = $2 WHERE id = $1", grantID, f.regionID)
		f.admin.expireRegionalStepUp(t, reviewer)
		wantError(t, f.admin.staff(http.MethodPost, reviewPath, approval, reviewer, reviewKey), 403, "STAFF_STEP_UP_REQUIRED")
		f.exec(t, "UPDATE public.staff_grants SET revoked_at = statement_timestamp() WHERE id = $1", grantID)
		wantError(t, f.admin.staff(http.MethodPost, reviewPath, approval, reviewer, reviewKey), 403, "ACCESS_DENIED")
		f.api(http.MethodPost, "/auth/logout", nil, applicant.access, "").want(t, http.StatusNoContent)
		wantError(t, f.api(http.MethodPost, responderApplicationPath, initial, applicant.access, applicationKey), 401, "AUTH_REQUIRED")
	})
}

func (f responderTestFixture) mobileActor(t *testing.T) responderActor {
	t.Helper()
	email := demoEmail(t)
	s := f.signIn(t, email, "")
	current := decode[profile](t, f.api(http.MethodGet, "/me", nil, s.Access, ""), http.StatusOK)
	return responderActor{id: current.ID, email: email, access: s.Access}
}

func (f responderTestFixture) grantResponderReviewer(t *testing.T, account string) string {
	t.Helper()
	var id string
	if err := f.db.QueryRow(f.ctx, `
		INSERT INTO public.staff_grants (account_id, role, region_id) VALUES ($1, 'moderator', $2) RETURNING id`,
		account, f.regionID).Scan(&id); err != nil {
		t.Fatal("could not grant a synthetic reviewer regional scope")
	}
	return id
}

func (f responderTestFixture) testResponderApplication(
	t *testing.T, applicant, outsider responderActor, otherRegion string, initial responderApplication, area responderArea, key string,
) (string, string) {
	for _, actor := range []responderActor{applicant, outsider} {
		absent := f.ownResponderProfile(t, actor.access)
		if absent.ID != actor.id || absent.Status != "not_applied" || absent.Availability != "paused" ||
			absent.DisplayName != nil || absent.Organization != nil || absent.Contact != nil || absent.RegionID != nil ||
			absent.Center != nil || absent.Radius != nil || absent.Proposal != nil ||
			absent.AnimalTypes == nil || len(absent.AnimalTypes) != 0 || absent.Requested == nil || len(absent.Requested) != 0 ||
			absent.Approved == nil || len(absent.Approved) != 0 {
			t.Fatal("an account without an application did not receive its empty own profile")
		}
	}
	f.assertEligibleRespondersCases(t, applicant.access)
	wantError(t, f.api(http.MethodGet, responderProfilePath, nil, "", ""), 401, "AUTH_REQUIRED")
	wantError(t, f.api(http.MethodPost, responderApplicationPath, initial, "", newID(t)), 401, "AUTH_REQUIRED")
	for _, invalid := range []struct {
		name, code string
		edit       func(*responderApplication)
	}{
		{"invalid contact", "VALIDATION_FAILED", func(a *responderApplication) { a.Contact.Value = "invalid address" }},
		{"unrecognized capability", "VALIDATION_FAILED", func(a *responderApplication) { a.RequestedCapabilities = []string{"invalid"} }},
		{"duplicate animal type", "VALIDATION_FAILED", func(a *responderApplication) { a.AnimalTypes = []string{"dog", "dog"} }},
		{"radius below minimum", "VALIDATION_FAILED", func(a *responderApplication) { a.Radius = 999 }},
		{"radius above regional policy", "OUTSIDE_SERVICE_AREA", func(a *responderApplication) { a.Radius = 3001 }},
		{"point outside the selected region", "OUTSIDE_SERVICE_AREA", func(a *responderApplication) { a.Center.Lon = -143.99 }},
		{"disabled region", "OUTSIDE_SERVICE_AREA", func(a *responderApplication) { a.RegionID, a.Center.Lon = otherRegion, -143.99 }},
	} {
		t.Run(invalid.name, func(t *testing.T) {
			body := initial
			invalid.edit(&body)
			wantError(t, f.api(http.MethodPost, responderApplicationPath, body, applicant.access, newID(t)), 400, invalid.code)
		})
	}

	r := f.api(http.MethodPost, responderApplicationPath, initial, applicant.access, key)
	pending := decode[responderProfile](t, r, http.StatusCreated)
	assertCaseNoStore(t, r)
	if pending.ID != applicant.id || pending.Status != "pending_review" || pending.Availability != "available" ||
		pending.RegionID == nil || *pending.RegionID != initial.RegionID || pending.Contact == nil || *pending.Contact != initial.Contact ||
		pending.DisplayName == nil || *pending.DisplayName != initial.DisplayName ||
		pending.Organization == nil || *pending.Organization != initial.OrganizationName ||
		pending.Center != nil || pending.Radius != nil || pending.Approved == nil || len(pending.Approved) != 0 ||
		!slices.Equal(pending.Requested, initial.RequestedCapabilities) || pending.Proposal == nil || pending.Proposal.ID == "" ||
		pending.Proposal.Center != initial.Center || pending.Proposal.Radius != initial.Radius {
		t.Fatal("application supplied incorrect pending profile or an effective area")
	}
	f.assertResponderRole(t, applicant.access, false)
	f.assertEligibleRespondersCases(t, applicant.access)
	wantError(t, f.api(http.MethodPost, responderApplicationPath, initial, applicant.access, newID(t)), 409, "RESPONDER_APPLICATION_CONFLICT")
	changedApplication := initial
	changedApplication.DisplayName = "DEMO Different Name"
	wantError(t, f.api(http.MethodPost, responderApplicationPath, changedApplication, applicant.access, key), 409, "IDEMPOTENCY_KEY_REUSED")

	for field, value := range map[string]any{
		"id": outsider.id, "region_id": otherRegion, "verification_status": "approved",
		"organization_name": "DEMO Changed Organization", "approved_capabilities": []string{"veterinary_care"},
		"requested_capabilities": []string{"veterinary_care"}, "verification_contact": initial.Contact,
	} {
		t.Run("rejects protected "+field, func(t *testing.T) {
			patch := map[string]any{field: value, "availability": "paused"}
			wantError(t, f.api(http.MethodPatch, responderProfilePath, patch, applicant.access, newID(t)), 400, "VALIDATION_FAILED")
		})
	}
	wantError(t, f.api(http.MethodPatch, "/me", map[string][]string{"roles": {"responder"}}, applicant.access, ""), 400, "VALIDATION_FAILED")
	wantError(t, f.api(http.MethodPatch, responderProfilePath, map[string]any{"availability": "available"}, outsider.access, newID(t)), 409, "RESPONDER_APPLICATION_CONFLICT")
	wantError(t, f.api(http.MethodPatch, responderProfilePath, map[string]any{"area_center": area.Center}, applicant.access, newID(t)), 400, "VALIDATION_FAILED")
	wantError(t, f.api(http.MethodPatch, responderProfilePath, map[string]any{"area_center": area.Center, "radius_m": 3001}, applicant.access, newID(t)), 400, "OUTSIDE_SERVICE_AREA")
	patch := map[string]any{
		"area_center": area.Center, "radius_m": area.Radius, "notification_preferences": map[string]bool{"new_case_push": false},
	}
	patchKey := newID(t)
	updated := decode[responderProfile](t, f.api(http.MethodPatch, responderProfilePath, patch, applicant.access, patchKey), http.StatusOK)
	if updated.Status != "pending_review" || updated.Availability != pending.Availability || updated.Preferences.NewCasePush ||
		updated.Center != nil || updated.Radius != nil || len(updated.Approved) != 0 || updated.Proposal == nil ||
		updated.Proposal.ID == "" || updated.Proposal.ID == pending.Proposal.ID || updated.Proposal.Center != area.Center ||
		updated.Proposal.Radius != area.Radius {
		t.Fatal("owner settings did not replace the pending proposal independently of approval")
	}
	for _, replayCommand := range []struct {
		reply  response
		status int
	}{
		{f.api(http.MethodPost, responderApplicationPath, initial, applicant.access, key), http.StatusCreated},
		{f.api(http.MethodPatch, responderProfilePath, patch, applicant.access, patchKey), http.StatusOK},
	} {
		replay := decode[responderProfile](t, replayCommand.reply, replayCommand.status)
		if replay.Proposal == nil || *replay.Proposal != *updated.Proposal {
			t.Fatal("replay lost or replaced the current area proposal")
		}
		assertCaseNoStore(t, replayCommand.reply)
	}
	return pending.Proposal.ID, updated.Proposal.ID
}

func (f responderTestFixture) ownResponderProfile(t *testing.T, access string) responderProfile {
	t.Helper()
	r := f.api(http.MethodGet, responderProfilePath, nil, access, "")
	current := decode[responderProfile](t, r, http.StatusOK)
	assertCaseNoStore(t, r)
	return current
}

func (f responderTestFixture) assertResponderRole(t *testing.T, access string, want bool) {
	t.Helper()
	current := decode[profile](t, f.api(http.MethodGet, "/me", nil, access, ""), http.StatusOK)
	if slices.Contains(current.Roles, "responder") != want {
		t.Fatal("the account responder role disagreed with current verification")
	}
}

func (f responderTestFixture) testInitialResponderReview(
	t *testing.T, applicant, foreign responderActor, reviewerID string, reviewer, self staffCredentials,
	factor staffMFASetup, approval responderReview, staleAreaID, reviewKey string,
) {
	path := "/responders/" + applicant.id
	foreignPath := "/responders/" + foreign.id
	queuePath := "/responders?verification_status=pending_review&area_review_pending=true&limit=1"
	queueReply := f.admin.staff(http.MethodGet, queuePath, nil, reviewer, "")
	queue := decode[regionalPage[caseObject]](t, queueReply, http.StatusOK)
	assertCaseNoStore(t, queueReply)
	if len(queue.Items) != 1 || queue.Next != nil || caseString(queue.Items[0], "id") != applicant.id ||
		caseString(queue.Items[0], "verification_status") != "pending_review" || string(queue.Items[0]["area_review_pending"]) != "true" {
		t.Fatal("the queue failed to scope pending applications before pagination")
	}
	assertCaseFields(t, queue.Items[0], "id", "region_id", "verification_status", "requested_capabilities", "updated_at", "area_review_pending")
	detailReply := f.admin.staff(http.MethodGet, path, nil, reviewer, "")
	detail := decode[responderProfile](t, detailReply, http.StatusOK)
	assertCaseNoStore(t, detailReply)
	if detail.ID != applicant.id || detail.RegionID == nil || *detail.RegionID != f.regionID || detail.Center != nil ||
		detail.Proposal == nil || detail.Proposal.ID != approval.AreaID || detail.Contact != nil ||
		bytes.Contains(detailReply.body, []byte(responderTestContact)) || bytes.Contains(detailReply.body, []byte(`"verification_contact"`)) {
		t.Fatal("staff detail failed to expose the current proposal or exposed the private contact")
	}
	wantError(t, f.admin.staff(http.MethodGet, foreignPath, nil, reviewer, ""), 404, "NOT_FOUND")
	contactRequest := map[string]string{"reason": "DEMO verify the application contact"}
	wantError(t, f.admin.staff(http.MethodPost, path+"/contact", contactRequest, reviewer, ""), 403, "STAFF_STEP_UP_REQUIRED")
	wantError(t, f.admin.staff(http.MethodPost, path+"/review", approval, reviewer, reviewKey), 403, "STAFF_STEP_UP_REQUIRED")
	f.admin.regionalStepUp(t, reviewer, factor)
	noCSRF := staffCredentials{cookie: reviewer.cookie}
	wantError(t, f.admin.staff(http.MethodPost, path+"/contact", contactRequest, noCSRF, ""), 403, "CSRF_INVALID")
	wantError(t, f.admin.staff(http.MethodPost, path+"/review", approval, noCSRF, reviewKey), 403, "CSRF_INVALID")
	wrongOrigin := f.admin
	wrongOrigin.origin = "https://different-origin.example.invalid"
	wantError(t, wrongOrigin.staff(http.MethodPost, path+"/review", approval, reviewer, reviewKey), 403, "CSRF_INVALID")
	wantError(t, f.admin.staff(http.MethodPost, foreignPath+"/contact", contactRequest, reviewer, ""), 404, "NOT_FOUND")
	wantError(t, f.admin.staff(http.MethodPost, foreignPath+"/review", approval, reviewer, newID(t)), 404, "NOT_FOUND")
	wantError(t, f.admin.staff(http.MethodPost, path+"/review", approval, self, newID(t)), 403, "ACCESS_DENIED")

	for range 2 {
		reply := f.admin.staff(http.MethodPost, path+"/contact", contactRequest, reviewer, "")
		contact := decode[caseObject](t, reply, http.StatusOK)
		assertCaseNoStore(t, reply)
		assertCaseFields(t, contact, "type", "value")
		if caseString(contact, "type") != "email" || caseString(contact, "value") != responderTestContact {
			t.Fatal("the audited disclosure did not return the applicant's verification contact")
		}
	}
	for _, areaID := range []string{"", staleAreaID, newID(t)} {
		invalid := approval
		invalid.AreaID = areaID
		wantError(t, f.admin.staff(http.MethodPost, path+"/review", invalid, reviewer, newID(t)), 409, "RESPONDER_AREA_REQUEST_CONFLICT")
	}
	for _, capabilities := range [][]string{{"basic_assistance", "basic_assistance"}, {"veterinary_care"}} {
		invalid := approval
		invalid.Capabilities = capabilities
		wantError(t, f.admin.staff(http.MethodPost, path+"/review", invalid, reviewer, newID(t)), 400, "VALIDATION_FAILED")
	}
	t.Run("notice failure rolls back the decision before a retry", func(t *testing.T) {
		f.caseDDL(t, `ALTER TABLE public.in_app_notifications ADD CONSTRAINT demo_fail_review_notice
 CHECK (type <> 'responder_verification_decided') NOT VALID`)
		t.Cleanup(func() {
			f.caseDDL(t, "ALTER TABLE public.in_app_notifications DROP CONSTRAINT demo_fail_review_notice")
		})
		wantError(t, f.admin.staff(http.MethodPost, path+"/review", approval, reviewer, reviewKey), 503, "PROVIDER_UNAVAILABLE")
		var unchanged bool
		err := f.db.QueryRow(f.ctx, `SELECT verification_status='pending_review' AND requested_area_id=$2
 AND NOT EXISTS (SELECT 1 FROM public.responder_reviews WHERE responder_id=$1)
 FROM public.responder_profiles WHERE user_id=$1`, applicant.id, approval.AreaID).Scan(&unchanged)
		if err != nil || !unchanged {
			t.Fatal("failed notice left a review, status change or lost proposal")
		}
		f.assertResponderRole(t, applicant.access, false)
	})
	first, retry := race(func() response {
		return f.admin.staff(http.MethodPost, path+"/review", approval, reviewer, reviewKey)
	})
	decision := decode[responderReviewResult](t, first, http.StatusOK)
	replay := decode[responderReviewResult](t, retry, http.StatusOK)
	for _, reply := range []response{first, retry} {
		assertCaseNoStore(t, reply)
		if bytes.Contains(reply.body, []byte(responderTestContact)) {
			t.Fatal("staff decision disclosed the private contact")
		}
	}
	if decision.Review.ID == "" || replay.Review.ID != decision.Review.ID || decision.Review.ReviewerID != reviewerID ||
		decision.Review.Outcome != "approved" || !slices.Equal(decision.Review.Capabilities, approval.Capabilities) ||
		decision.Responder.Status != "approved" || decision.Responder.ID != applicant.id || decision.Responder.Contact != nil ||
		!slices.Equal(decision.Responder.Approved, approval.Capabilities) || decision.Responder.Proposal != nil ||
		decision.Responder.Center == nil || *decision.Responder.Center != detail.Proposal.Center ||
		decision.Responder.Radius == nil || *decision.Responder.Radius != detail.Proposal.Radius {
		t.Fatal("concurrent decision replay did not preserve a single immutable approval of the selected proposal")
	}
	changed := approval
	changed.Reason = "DEMO different decision reason"
	wantError(t, f.admin.staff(http.MethodPost, path+"/review", changed, reviewer, reviewKey), 409, "IDEMPOTENCY_KEY_REUSED")
	wantError(t, f.admin.staff(http.MethodPost, path+"/contact", contactRequest, reviewer, ""), 409, "RESPONDER_REVIEW_CONFLICT")
	f.assertSafeResponderAudit(t, applicant.id, reviewerID, reviewer, "read_private", "Contact for responder application verification", 2)
	f.assertSafeResponderAudit(t, applicant.id, reviewerID, reviewer, "change_status", "Responder verification outcome: approved", 1)
	f.assertResponderRole(t, applicant.access, true)
}

func (f responderTestFixture) assertSafeResponderAudit(
	t *testing.T, account, reviewerID string, reviewer staffCredentials, action, safeReason string, want int,
) {
	t.Helper()
	path := "/audit?target_type=responder&target_id=" + account + "&action=" + action
	r := f.admin.staff(http.MethodGet, path, nil, reviewer, "")
	page := decode[regionalPage[caseObject]](t, r, http.StatusOK)
	assertCaseNoStore(t, r)
	for _, private := range []string{responderTestContact, `"verification_contact"`, `"area_center"`, `"lat"`, `"lon"`} {
		if bytes.Contains(r.body, []byte(private)) {
			t.Fatal("staff audit exposed verification contact or coordinates")
		}
	}
	count := 0
	for _, entry := range page.Items {
		if caseString(entry, "reason") != safeReason {
			continue
		}
		if caseString(entry, "actor_id") != reviewerID || caseString(entry, "region_id") != f.regionID ||
			caseString(entry, "target_id") != account || caseString(entry, "target_type") != "responder" ||
			caseString(entry, "action") != action || caseString(entry, "created_at") == "" {
			t.Fatal("staff audit failed to bind the actor, target, scope and time")
		}
		count++
	}
	if count != want || page.Next != nil {
		t.Fatalf("expected %d scoped audit entries for %s, got %d", want, action, count)
	}
}

func (f responderTestFixture) testResponderEligibility(
	t *testing.T, applicant, outsider, foreign, reporter responderActor, dog publishedCase, otherRegion string,
	reviewer staffCredentials, area responderArea, initial responderApplication, applicationKey string,
) {
	cat := f.publishResponderCase(t, reporter, "cat", area.Center, "injured")
	publicOnly := f.publishResponderCase(t, reporter, "cat", geo.Point{Lat: area.Center.Lat, Lon: -144.05}, "injured")
	restricted := f.publishResponderCase(t, reporter, "dog", area.Center, "suspected_cruelty")
	accepted := f.publishResponderCase(t, reporter, "dog", area.Center, "injured")
	f.exec(t, "UPDATE public.cases SET status = 'accepted' WHERE id = $1", accepted.ID)

	// Give the cases opposite point/radius relationships to distinguish matching from display distance.
	dog.PublicPoint = &geo.Point{Lat: area.Center.Lat, Lon: -144.05}
	f.exec(t, `UPDATE public.case_locations SET public_position = ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography WHERE case_id = $1`,
		dog.ID, dog.PublicPoint.Lon, dog.PublicPoint.Lat)
	f.exec(t, `UPDATE public.case_locations SET public_position = ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography WHERE case_id = $1`,
		publicOnly.ID, area.Center.Lon, area.Center.Lat)

	specialist := f.mobileActor(t)
	wildlife := make([]publishedCase, 0, 3)
	for _, animal := range []string{"bird", "wild_mammal", "reptile"} {
		wildlife = append(wildlife, f.publishResponderCase(t, specialist, animal, area.Center, "injured"))
	}
	for _, animal := range []string{"other", "unknown"} {
		f.publishResponderCase(t, specialist, animal, area.Center, "injured")
	}
	foreignCases := f
	foreignCases.regionID = otherRegion
	foreignCase := foreignCases.publishResponderCase(t, foreign, "dog", geo.Point{Lat: area.Center.Lat, Lon: -143.999}, "injured")
	selfCase := f.publishResponderCase(t, applicant, "dog", area.Center, "injured")
	blockedByResponder := f.publishResponderCase(t, outsider, "dog", area.Center, "injured")
	other := f.mobileActor(t)
	blockedByReporter := f.publishResponderCase(t, other, "dog", area.Center, "injured")
	f.exec(t, `INSERT INTO public.user_blocks (blocker_id, blocked_user_id, created_at)
		VALUES ($1, $2, statement_timestamp()), ($3, $1, statement_timestamp())`, applicant.id, outsider.id, other.id)

	eligible := f.assertEligibleRespondersCases(t, applicant.access, dog.ID, cat.ID)
	var displayDistance int
	if err := f.db.QueryRow(f.ctx, `
		SELECT (round(ST_Distance(ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography, public_position) / 100) * 100)::integer
		FROM public.case_locations WHERE case_id = $1`, dog.ID, area.Center.Lon, area.Center.Lat).Scan(&displayDistance); err != nil {
		t.Fatal("could not calculate the synthetic public distance")
	}
	if displayDistance <= area.Radius {
		t.Fatal("case fixture does not distinguish the public distance from eligibility")
	}
	assertPreacceptResponderCase(t, eligible[dog.ID], dog, &displayDistance)
	detail := f.api(http.MethodGet, "/cases/"+dog.ID, nil, applicant.access, "")
	assertPreacceptResponderCase(t, decode[caseObject](t, detail, http.StatusOK), dog, &displayDistance)
	assertCaseNoStore(t, detail)
	f.assertPublicDog(t, dog, outsider.access)
	for _, excluded := range []string{publicOnly.ID, accepted.ID, foreignCase.ID, blockedByResponder.ID, blockedByReporter.ID, wildlife[0].ID} {
		r := f.api(http.MethodGet, "/cases/"+excluded, nil, applicant.access, "")
		item := decode[caseObject](t, r, http.StatusOK)
		assertCaseFields(t, item, "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district")
		if caseString(item, "id") != excluded {
			t.Fatal("public fallback returned a different case")
		}
	}
	wantError(t, f.api(http.MethodGet, "/cases/"+restricted.ID, nil, applicant.access, ""), 404, "NOT_FOUND")
	own := decode[publishedCase](t, f.api(http.MethodGet, "/cases/"+selfCase.ID, nil, applicant.access, ""), http.StatusOK)
	if own.ReporterID != applicant.id || own.Location == nil || own.Description == nil {
		t.Fatal("an approved responder lost the reporter projection of their own case")
	}
	f.assertEligibleRespondersCases(t, outsider.access)

	// A new area proposal cannot affect matching while it awaits a separate decision.
	newCenter := geo.Point{Lat: -37.75, Lon: -144.50}
	proposal := map[string]any{"area_center": newCenter, "radius_m": area.Radius}
	proposed := decode[responderProfile](t, f.api(http.MethodPatch, responderProfilePath, proposal, applicant.access, newID(t)), http.StatusOK)
	if proposed.Center == nil || *proposed.Center != area.Center || proposed.Proposal == nil || proposed.Proposal.Center != newCenter ||
		proposed.Proposal.ID == "" || proposed.Proposal.ID == area.ID {
		t.Fatal("a proposal from an approved responder changed the current area")
	}
	f.assertEligibleRespondersCases(t, applicant.access, dog.ID, cat.ID)
	capabilityReview := responderReview{
		Outcome: "approved", Capabilities: []string{"basic_assistance", "wildlife_handling"},
		Reason: "DEMO confirm both requested capabilities",
	}
	change := decode[responderReviewResult](t, f.admin.staff(http.MethodPost, "/responders/"+applicant.id+"/review", capabilityReview, reviewer, newID(t)), http.StatusOK)
	if !slices.Equal(change.Responder.Approved, capabilityReview.Capabilities) || change.Responder.Center == nil ||
		*change.Responder.Center != area.Center || change.Responder.Proposal == nil || *change.Responder.Proposal != *proposed.Proposal {
		t.Fatal("capability-only review changed the current area or consumed its pending replacement")
	}
	ids := []string{dog.ID, cat.ID}
	for _, item := range wildlife {
		ids = append(ids, item.ID)
	}
	eligible = f.assertEligibleRespondersCases(t, applicant.access, ids...)
	for _, item := range wildlife {
		assertPreacceptResponderCase(t, eligible[item.ID], item, nil)
	}

	f.exec(t, "UPDATE public.service_regions SET enabled = false WHERE id = $1", f.regionID)
	f.assertEligibleRespondersCases(t, applicant.access)
	wantError(t, f.api(http.MethodGet, "/cases/"+dog.ID, nil, applicant.access, ""), 404, "NOT_FOUND")
	if own := f.ownResponderProfile(t, applicant.access); own.Status != "approved" {
		t.Fatal("disabled coverage prevented reading the current verification status")
	}
	f.exec(t, "UPDATE public.service_regions SET enabled = true WHERE id = $1", f.regionID)
	f.assertEligibleRespondersCases(t, applicant.access, ids...)

	pause := map[string]string{"availability": "paused"}
	pauseKey := newID(t)
	paused := decode[responderProfile](t, f.api(http.MethodPatch, responderProfilePath, pause, applicant.access, pauseKey), http.StatusOK)
	if paused.Availability != "paused" || paused.Status != "approved" || !slices.Equal(paused.Approved, capabilityReview.Capabilities) {
		t.Fatal("pausing assistance changed verification or approved capabilities")
	}
	f.assertResponderRole(t, applicant.access, true)
	f.assertEligibleRespondersCases(t, applicant.access)
	f.assertPublicDog(t, dog, applicant.access)
	active := f.api(http.MethodGet, "/responder/cases?scope=active", nil, applicant.access, "")
	activeCases := decode[casePage[caseObject]](t, active, http.StatusOK)
	assertCaseNoStore(t, active)
	if activeCases.Scope != "active" || activeCases.Items == nil || len(activeCases.Items) != 0 || activeCases.Next != nil {
		t.Fatal("the active scope did not return an empty assignment page")
	}
	replayedApplication := decode[responderProfile](t, f.api(http.MethodPost, responderApplicationPath, initial, applicant.access, applicationKey), http.StatusCreated)
	if replayedApplication.Status != "approved" || replayedApplication.Availability != "paused" || replayedApplication.Proposal == nil ||
		*replayedApplication.Proposal != *proposed.Proposal || replayedApplication.Contact == nil || *replayedApplication.Contact != initial.Contact {
		t.Fatal("authorized application replay did not use the latest own profile")
	}
	f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "available"}, applicant.access, newID(t)).want(t, http.StatusOK)
	replayedPause := decode[responderProfile](t, f.api(http.MethodPatch, responderProfilePath, pause, applicant.access, pauseKey), http.StatusOK)
	if replayedPause.Availability != "available" {
		t.Fatal("replaying a pause overrode current availability")
	}
	f.assertEligibleRespondersCases(t, applicant.access, ids...)
}

func (f responderTestFixture) testResponderDenials(
	t *testing.T, applicant, outsider responderActor, dog publishedCase,
	reviewer staffCredentials, initial responderApplication,
) {
	suspend := responderReview{Outcome: "suspended", Reason: "DEMO temporarily suspend verified assistance"}
	path := "/responders/" + applicant.id + "/review"
	result := decode[responderReviewResult](t, f.admin.staff(http.MethodPost, path, suspend, reviewer, newID(t)), http.StatusOK)
	if result.Responder.Status != "suspended" || result.Review.Outcome != "suspended" ||
		len(result.Responder.Approved) != 0 || result.Responder.Center == nil {
		t.Fatal("suspension failed to revoke approval while retaining the recorded area")
	}
	f.assertResponderRole(t, applicant.access, false)
	f.assertEligibleRespondersCases(t, applicant.access)

	fallback := decode[caseObject](t, f.api(http.MethodGet, "/cases/"+dog.ID, nil, applicant.access, ""), http.StatusOK)
	assertCaseFields(t, fallback, "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district")
	wantError(t, f.api(http.MethodPost, responderApplicationPath, initial, applicant.access, newID(t)),
		http.StatusConflict, "RESPONDER_APPLICATION_CONFLICT")

	initial.Contact.Value = "demo-reapply@example.invalid"
	first := decode[responderProfile](t, f.api(http.MethodPost, responderApplicationPath, initial, outsider.access, newID(t)), http.StatusCreated)
	if first.Proposal == nil {
		t.Fatal("initial application did not create a proposal")
	}
	reject := responderReview{Outcome: "rejected", Reason: "DEMO insufficient evidence for manual verification"}
	path = "/responders/" + outsider.id + "/review"
	rejected := decode[responderReviewResult](t, f.admin.staff(http.MethodPost, path, reject, reviewer, newID(t)), http.StatusOK)
	if rejected.Responder.Status != "rejected" || rejected.Review.Outcome != "rejected" || rejected.Responder.Proposal != nil {
		t.Fatal("rejecting the application failed to discard the unapproved proposal")
	}
	reapplied := decode[responderProfile](t, f.api(http.MethodPost, responderApplicationPath, initial, outsider.access, newID(t)), http.StatusCreated)
	if reapplied.Status != "pending_review" || reapplied.Proposal == nil || reapplied.Proposal.ID == first.Proposal.ID {
		t.Fatal("reapplying did not create a new reviewable proposal")
	}
}

func (f responderTestFixture) publishResponderCase(t *testing.T, reporter responderActor, animal string, point geo.Point, situation string) publishedCase {
	t.Helper()
	command := f.publication(t)
	command.Animal, command.Situation = animal, situation
	command.Location.Lat, command.Location.Lon = point.Lat, point.Lon
	return f.assertPublished(t, f.createCase(command, reporter.access, newID(t)), reporter.id, command)
}

func (f responderTestFixture) assertEligibleRespondersCases(t *testing.T, access string, expectedIDs ...string) map[string]caseObject {
	t.Helper()
	reply := f.api(http.MethodGet, responderEligiblePath, nil, access, "")
	page := decode[casePage[caseObject]](t, reply, http.StatusOK)
	assertCaseNoStore(t, reply)
	if page.Scope != "eligible" || page.Items == nil || len(page.Items) != len(expectedIDs) || page.Next != nil {
		t.Fatalf("expected a complete eligible page with %d cases, got %d", len(expectedIDs), len(page.Items))
	}
	items := make(map[string]caseObject, len(page.Items))
	for _, item := range page.Items {
		items[caseString(item, "id")] = item
	}
	for _, id := range expectedIDs {
		if _, ok := items[id]; !ok {
			t.Fatal("eligible page did not include the full expected case set")
		}
	}
	return items
}

func (f responderTestFixture) assertPublicDog(t *testing.T, expected publishedCase, access string) {
	t.Helper()
	reply := f.api(http.MethodGet, "/cases/"+expected.ID, nil, access, "")
	assertPublicCase(t, decode[caseObject](t, reply, http.StatusOK), expected.ID, expected.PublicPoint)
}

func assertPreacceptResponderCase(t *testing.T, item caseObject, expected publishedCase, distance *int) {
	t.Helper()
	assertCaseFields(t, item, "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district",
		"observations", "urgency", "version", "approximate_distance_m", "media_placeholders")
	if caseString(item, "id") != expected.ID || caseString(item, "animal_type") != expected.Animal ||
		caseString(item, "situation") != expected.Situation || caseString(item, "status") != "open" ||
		caseString(item, "urgency") != expected.Urgency || string(item["media_placeholders"]) != "[]" {
		t.Fatal("pre-acceptance projection did not preserve safe case details")
	}
	var publicPoint *geo.Point
	var approximateDistance *int
	if json.Unmarshal(item["approximate_point"], &publicPoint) != nil || json.Unmarshal(item["approximate_distance_m"], &approximateDistance) != nil {
		t.Fatal("pre-acceptance projection returned invalid public spatial data")
	}
	if (publicPoint == nil) != (expected.PublicPoint == nil) || publicPoint != nil && *publicPoint != *expected.PublicPoint ||
		(approximateDistance == nil) != (distance == nil) || approximateDistance != nil && *approximateDistance != *distance {
		t.Fatal("pre-acceptance projection did not derive its display geometry from the public point")
	}
}
