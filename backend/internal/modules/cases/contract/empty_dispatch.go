package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// EmptyDispatch is the applicable dispatch whose original delivery statement found no candidates.
type EmptyDispatch struct {
	CaseID             value.ID
	DispatchGeneration int32
	SourceAt           time.Time
}

// EmptyDispatchRecorder records the immediate outcome in the caller's transaction.
type EmptyDispatchRecorder interface {
	RecordEmptyDispatch(context.Context, EmptyDispatch) error
}
