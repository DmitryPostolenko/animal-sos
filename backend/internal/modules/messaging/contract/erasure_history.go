package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ErasureHistoryWriter invalidates case chat history cursors during account intake.
type ErasureHistoryWriter interface {
	AdvanceHistoryRevision(context.Context, value.ID) error
}
