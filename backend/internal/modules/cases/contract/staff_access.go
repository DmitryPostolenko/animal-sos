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
	Assignment(context.Context, value.ID) (value.ID, error)
	Clock(context.Context) (time.Time, error)
	Handoff(context.Context, value.ID) error
}
