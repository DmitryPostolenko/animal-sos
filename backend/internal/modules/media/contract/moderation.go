package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ModerationTarget locks the owner's row and applies an approved decision
// on the caller's transaction; authorization and commit stay with Staff.
type ModerationTarget interface {
	LockReviewMedia(ctx context.Context, id value.ID, caseID value.ID) (LockedReviewMedia, error)
	ApplyDecision(ctx context.Context, p ModerationDecision) (ModerationResult, error)
}

type ModerationDecision struct {
	MediaID     value.ID
	Moderation  string
	Sensitivity string
}

// ModerationResult reports the stored state, including trigger adjustments.
type ModerationResult struct {
	Processing  string
	Moderation  string
	Sensitivity string
}

type LockedReviewMedia struct {
	ID          value.ID
	Processing  string
	Moderation  string
	Sensitivity string
}
