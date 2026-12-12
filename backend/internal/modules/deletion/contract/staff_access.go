package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Requests is bound to the caller transaction after staff authorization.
type Requests interface {
	LockDeletionAccount(ctx context.Context, id value.ID) (value.ID, error)
	LockDeletionCase(ctx context.Context, id value.ID) (StaffLockDeletionCaseResult, error)
	DeletionPage(ctx context.Context, p StaffDeletionPageParams) ([]Status, error)
}
