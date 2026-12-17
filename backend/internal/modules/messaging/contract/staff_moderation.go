package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ModerationTarget locks the owner's row and applies an approved decision
// on the caller's transaction; authorization and commit stay with Staff.
type ModerationTarget interface {
	LockMessage(ctx context.Context, id value.ID, caseID value.ID) (LockedMessage, error)
	ApplyMessageDecision(ctx context.Context, messageID value.ID, state string) (ModerationResult, error)
}

type ModerationResult struct {
	State     string
	UpdatedAt *time.Time
}

type LockedMessage struct {
	ID        value.ID
	EventID   value.ID
	State     string
	UpdatedAt *time.Time
}
