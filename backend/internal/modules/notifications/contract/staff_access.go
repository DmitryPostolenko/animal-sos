package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Jobs is bound to the caller transaction after staff authorization.
type Jobs interface {
	Operations(ctx context.Context, globalScope bool, regions []value.ID, regionID value.ID) (QueueHealth, error)
	JobPage(ctx context.Context, p StaffJobPageParams) ([]JobSummary, error)
	JobSource(ctx context.Context, targetID value.ID, globalScope bool, regions []value.ID) (StaffJobSourceResult, error)
	LockJobCase(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error)
	Requeue(ctx context.Context, targetID value.ID, source string, caseID value.ID) (int64, error)
	JobDetail(ctx context.Context, targetID value.ID, source string, globalScope bool, regions []value.ID) (JobSummary, error)
}
