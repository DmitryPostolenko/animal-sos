package application

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/domain"
)

// AuthorizeReview runs after scope checks. Never start step-up for a self review.
func AuthorizeReview(access domain.ReviewAccess, denySelf, stepUp func() error) error {
	if !access.Protected {
		return nil
	}
	if access.Self {
		return denySelf()
	}
	return stepUp()
}
