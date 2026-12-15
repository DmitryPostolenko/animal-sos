package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ErasureJobs owns the operator review task and outstanding delivery work for the case at erasure intake.
type ErasureJobs interface {
	QueueErasureReviewTask(ctx context.Context, caseID value.ID) error
	RetireCaseJobsForErasure(ctx context.Context, caseID value.ID) error
}
