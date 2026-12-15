package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ResponseEvaluationScheduler inserts the deduplicated deadline job inside
// the caller's dispatch transaction.
type ResponseEvaluationScheduler interface {
	ScheduleResponseEvaluation(ctx context.Context, p ResponseEvaluationSchedule) error
}

// OutboxDeliveryOperations are the Cases operations bound to the delivery transaction.
type OutboxDeliveryOperations interface {
	CaseJobReader
	OutboxAcknowledger
	ResponseEvaluationScheduler
	ResponseObserver
}

type ResponseEvaluationSchedule struct {
	EventID            value.ID
	DispatchGeneration int32
	DueAt              time.Time
}
