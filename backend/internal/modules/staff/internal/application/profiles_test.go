package application

import (
	"context"
	"testing"

	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type candidateLocks struct{ verification.Applicants }
type profileDesk struct {
	desk
	candidateLocks
	decisions int
}

func (d *profileDesk) Verification() verification.Verification { return d }
func (d *profileDesk) Applicants() verification.Applicants     { return d }
func (d *profileDesk) LockApplicant(context.Context, value.ID, bool, []value.ID) (value.ID, error) {
	return testID(4), nil
}

func (d *profileDesk) ResponderPage(context.Context, verification.StaffResponderPageParams) ([]verification.StaffResponderItem, error) {
	return []verification.StaffResponderItem{{}}, nil
}

func (d *profileDesk) Responder(_ context.Context, id value.ID, _ bool, _ []value.ID, _ bool) (verification.StaffResponderResult, error) {
	return verification.StaffResponderResult{ID: id, RegionID: testID(2), VerificationStatus: "pending_review"}, nil
}

func (d *profileDesk) VerificationContact(context.Context, value.ID) (verification.StaffVerificationContactResult, error) {
	return verification.StaffVerificationContactResult{Type: "email"}, nil
}

func (d *profileDesk) Decide(context.Context, verification.Applicant, verification.Decision) (verification.Review, error) {
	d.decisions++
	return verification.Review{ID: testID(5)}, nil
}

func (d *profileDesk) Lookup(context.Context, value.ID, value.ID, value.ID) (verification.Review, error) {
	return verification.Review{ID: testID(5)}, nil
}

func TestStaffVerification(t *testing.T) {
	d := &profileDesk{}
	s := Profiles{Access: testAccess(), Work: inMemory[ProfilesStore](d)}
	ctx, c, id := t.Context(), signedIn(), testID(4)
	if page, err := s.ListResponders(ctx, c, ""); err != nil || len(page.Items) != 1 {
		t.Fatal(err)
	}
	if out, err := s.ReadResponderDetail(ctx, c, id); err != nil || out.ID != id {
		t.Fatal(err)
	}
	if _, err := s.ReadVerificationContact(ctx, c, testID(1)); err != errAccessDenied {
		t.Fatal(err)
	}
	if _, err := s.ReadVerificationContact(ctx, c, id); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := s.RecordResponderReview(ctx, c, id, request("approve"), ResponderReviewCommand{Outcome: "approved"}); err != nil {
			t.Fatal(err)
		}
	}
	if d.decisions != 1 {
		t.Fatal("replayed decision")
	}
}
