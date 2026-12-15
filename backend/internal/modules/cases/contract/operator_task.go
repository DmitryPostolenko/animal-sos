package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// OperatorTaskResolver records resolution of the task already locked by
// Staff in the same transaction. It does not lock the parent case.
type OperatorTaskResolver interface {
	ResolveOperatorTask(ctx context.Context, taskID value.ID) error
}
