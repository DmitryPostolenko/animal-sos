package contract

import (
	"context"
	"time"
)

// StalledSweep configures one selection and signal batch in the caller's transaction.
type StalledSweep struct {
	UrgentWindow, StandardWindow time.Duration
	Limit                        int32
}

type StalledSweepRecorder interface {
	SweepStalledCases(context.Context, StalledSweep) error
}
