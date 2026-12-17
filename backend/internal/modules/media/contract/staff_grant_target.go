package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// StaffGrantTargetReader selects and locks the current target in the caller's grant transaction.
type StaffGrantTargetReader interface {
	MediaTarget(context.Context, StaffGrantTargetParams) (StaffGrantTargetResult, error)
}

type StaffGrantTargetParams struct {
	ID          value.ID
	Rendition   string
	GlobalScope bool
	Regions     []value.ID
	ExpiresAt   time.Time
}

type StaffGrantTargetResult struct {
	RegionID    value.ID
	ObjectKey   string
	ContentType string
	ByteLimit   int64
	ExpiresAt   time.Time
}
