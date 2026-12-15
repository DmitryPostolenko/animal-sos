package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ErasureAccessWriter hides a case at the existing erasure request time.
type ErasureAccessWriter interface {
	HideForErasure(context.Context, value.ID, time.Time) error
}
