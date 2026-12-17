package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// SuspensionCase contains only the facts Staff needs to authorize a case
// already locked in its work transaction.
type SuspensionCase struct {
	ID       value.ID
	RegionID value.ID
	Version  int64
}

// SuspensionCoordination joins the caller's transaction. Staff must check
// every result in order before passing the authorized case IDs to Coordinate.
type SuspensionCoordination interface {
	LockCases(context.Context, value.ID) ([]SuspensionCase, error)
	Coordinate(context.Context, value.ID, []value.ID) error
}
