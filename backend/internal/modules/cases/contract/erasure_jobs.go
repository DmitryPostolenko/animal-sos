package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ErasureJobs retires only current delivery work for the case being erased.
type ErasureJobs interface {
	RetireCaseJobsForErasure(ctx context.Context, caseID value.ID) error
}
