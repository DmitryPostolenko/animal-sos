package command

import (
	"context"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/domain"
)

func TestApprovalRechecksOnlyTheAuthorizedArea(t *testing.T) {
	area := "requested"
	r := domain.Review{Status: "pending_review", Outcome: "approved", ProposedArea: area, SelectedArea: &area, Requested: []string{"transport"}, Approved: []string{"veterinary_care"}}
	checked := 0
	check := func(_ context.Context, proposal bool) error {
		checked++
		if !proposal {
			t.Error("checked wrong area")
		}
		return domain.ErrArea
	}
	if err := ValidateReview(t.Context(), r, check); err != domain.ErrCapability || checked != 0 {
		t.Fatal("unrequested capability admitted")
	}
	r.Approved = r.Requested
	if err := ValidateReview(t.Context(), r, check); err != domain.ErrArea || checked != 1 {
		t.Fatal("failed area check ignored")
	}
	r.Status, r.Outcome = "approved", "suspended"
	if err := ValidateReview(t.Context(), r, check); err != nil || checked != 1 {
		t.Fatal("suspension must not depend on approval coverage")
	}
}
