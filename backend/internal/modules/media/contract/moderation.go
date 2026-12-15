package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ModerationWriter applies a policy-approved decision to media locked by the
// caller in the same transaction. It does not own authorization or the commit.
type ModerationWriter interface {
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
