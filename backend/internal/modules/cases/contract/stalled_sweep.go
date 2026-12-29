package contract

import (
	"context"
	"time"
)

// ResponseThresholds sets the same inactivity windows for staff and delivery.
type ResponseThresholds struct{ Urgent, Standard time.Duration }

// StalledSweep configures one selection and signal batch in the caller's transaction.
type StalledSweep struct {
	UrgentWindow, StandardWindow time.Duration
	Limit                        int32
}

type StalledSweepRecorder interface {
	SweepStalledCases(context.Context, StalledSweep) error
}
