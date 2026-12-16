package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// CandidateDispatch is the fenced dispatch whose original delivery statement found candidates.
type CandidateDispatch struct {
	CaseID, EventID              value.ID
	DispatchGeneration           int32
	SourceAt                     time.Time
	Urgency                      string
	UrgentWindow, StandardWindow time.Duration
}

// CandidateDispatchRecorder records the waiting response and deadline in the caller's transaction.
type CandidateDispatchRecorder interface {
	RecordCandidateDispatch(context.Context, CandidateDispatch) error
}
