package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// MessageJobs retires delivery work only for the locked message's event.
type MessageJobs interface {
	SupersedeCaseMessage(ctx context.Context, eventID value.ID) error
}
