package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// CaseAccess is bound to the caller transaction after staff authorization.
type CaseAccess interface {
	CheckCaseScope(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (bool, error)
	Reader(bool, []value.ID) StaffReader
	// LockReportCaseRegion rechecks the scope after the report row is locked.
	LockReportCaseRegion(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error)
}
