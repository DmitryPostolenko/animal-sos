package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ErasureStatusWriter marks an account entering the confirmed erasure workflow.
type ErasureStatusWriter interface {
	MarkDeletionPending(context.Context, value.ID) error
}
