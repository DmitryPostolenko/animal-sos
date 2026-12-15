package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// OutboxRequeuer resets the failed case job in the caller's transaction.
// Staff supplies the previously authorized job and its locked parent case.
type OutboxRequeuer interface {
	RequeueCaseJob(ctx context.Context, p OutboxRequeue) (int64, error)
}

type OutboxRequeue struct {
	JobID  value.ID
	CaseID value.ID
}
