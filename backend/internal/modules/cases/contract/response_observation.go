package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ResponseObserver records the current dispatch observation inside the
// caller's delivery transaction.
type ResponseObserver interface {
	ObserveCaseResponse(ctx context.Context, p ResponseObservation) error
}

type ResponseObservation struct {
	CaseID             value.ID
	DispatchGeneration int32
	State              string
	DueAt              *time.Time
}
