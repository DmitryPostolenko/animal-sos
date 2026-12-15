package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// OutboxRetrier schedules another attempt or records exhaustion after failed
// delivery. A lease that is no longer current is a successful no-op.
type OutboxRetrier interface {
	RetryCaseJob(ctx context.Context, p OutboxRetry) error
}

// OutboxLeaseQueue holds the worker's pooled case-outbox operations.
type OutboxLeaseQueue interface {
	OutboxClaimer
	OutboxRetrier
}

type OutboxRetry struct {
	JobID, LeaseToken        value.ID
	MaxAttempts, DelayMillis int32
}
