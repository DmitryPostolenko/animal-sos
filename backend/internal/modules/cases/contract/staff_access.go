package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// CaseAccess is bound to the caller transaction after staff authorization.
type CaseAccess interface {
	CheckCaseScope(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (bool, error)
	Reader(bool, []value.ID) StaffReader
	ReadCaseModeration(ctx context.Context, id value.ID) (StaffReadCaseModerationResult, error)
	ModerateCase(ctx context.Context, p StaffModerateCaseParams) error
	ChangeVisibility(ctx context.Context, id value.ID, lon *float64, lat *float64) error
	Assignment(context.Context, value.ID) (value.ID, error)
	Clock(context.Context) (time.Time, error)
	RecordModeration(context.Context, value.ID, value.ID, time.Time) (value.ID, error)
	Handoff(context.Context, value.ID) error
	Dispatch(context.Context, value.ID, time.Time) error
}
