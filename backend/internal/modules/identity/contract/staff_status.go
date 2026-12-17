package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// AccountModerationTarget reads a locked summary and applies an approved
// status on the caller's transaction; Staff owns permission and commit.
type AccountModerationTarget interface {
	LockModerationAccount(ctx context.Context, id value.ID) (LockedModerationAccount, error)
	ChangeAccountStatus(ctx context.Context, change AccountStatusChange) error
}

type AccountStatusChange struct {
	AccountID value.ID
	Status    string
	RegionID  value.ID
}

type LockedModerationAccount struct {
	ID          value.ID
	Status      string
	DisplayName *string
	Locale      *string
	CreatedAt   *time.Time
}
