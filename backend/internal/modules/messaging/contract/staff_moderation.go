package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ModerationWriter changes the already locked message to the policy-approved
// state in the caller's transaction.
type ModerationWriter interface {
	ApplyMessageDecision(ctx context.Context, messageID value.ID, state string) (ModerationResult, error)
}

type ModerationResult struct {
	State     string
	UpdatedAt *time.Time
}
