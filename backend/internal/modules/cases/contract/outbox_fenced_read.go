package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// CaseJobReader acquires the existing case/region locks and then reads and
// locks the exact fenced job in the caller's delivery transaction.
type CaseJobReader interface {
	ReadFencedCaseJob(ctx context.Context, p CaseJobFence) (CaseJobEvent, bool, error)
}

type CaseJobFence struct {
	JobID, EventID, LeaseToken value.ID
}

type CaseJobEvent struct {
	Kind, EventType, Urgency                     string
	CaseID                                       value.ID
	DispatchGeneration                           int32
	Evaluated, ResponseSignaled, CurrentDispatch bool
	SourceAt                                     time.Time
	DueAt                                        *time.Time
}
