package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ResponseDeadline is an applicable, fenced response job with a recorded due time.
type ResponseDeadline struct {
	CaseID             value.ID
	DispatchGeneration int32
	DueAt              time.Time
}

// ResponseDeadlineEvaluator evaluates a due case in the caller's transaction.
// A false result without error means the fenced candidate read returned no row.
type ResponseDeadlineEvaluator interface {
	EvaluateCaseResponseDeadline(context.Context, ResponseDeadline) (bool, error)
}
