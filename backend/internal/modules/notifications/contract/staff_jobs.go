package contract

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type JobSummary struct {
	ID            value.ID   `json:"id"`
	RegionID      value.ID   `json:"region_id"`
	Kind          string     `json:"kind"`
	State         string     `json:"state"`
	Attempts      int32      `json:"attempts"`
	DueAt         *time.Time `json:"due_at"`
	LastSafeError *string    `json:"last_safe_error"`
}

type StaffJobPageParams struct {
	GlobalScope bool
	Regions     []value.ID
	RegionID    value.ID
	Kind        string
	State       string
	After       value.ID
	Limit       int
}

type StaffJobSourceResult struct {
	Source string
	CaseID value.ID
}

type QueueHealth struct {
	FailedJobs               int64
	UndeliveredNotifications int64
	OldestPendingJobDueAt    *time.Time
	ObservedAt               time.Time
	DueNotificationJobs      int64
	OldestDueNotificationAt  *time.Time
}
