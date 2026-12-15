package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// OutboxClaimer acquires leases for the requested case jobs in one statement.
type OutboxClaimer interface {
	ClaimCaseJobs(ctx context.Context, p OutboxClaim) ([]OutboxLease, error)
}

type OutboxClaim struct {
	Kinds                                []string
	BatchSize, MaxAttempts, LeaseSeconds int32
}

type OutboxLease struct {
	ID, EventID, LeaseToken value.ID
	Attempts                int32
}
