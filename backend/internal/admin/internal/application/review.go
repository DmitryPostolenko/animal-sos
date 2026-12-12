package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/domain"
)

type CheckArea func(ctx context.Context, proposal bool) error

// ValidateReview checks geography only when the decision would grant capabilities.
func ValidateReview(ctx context.Context, review domain.Review, check CheckArea) error {
	if err := review.Validate(); err != nil {
		return err
	}
	if review.Outcome != "approved" {
		return nil
	}
	return check(ctx, review.SelectedArea != nil)
}
