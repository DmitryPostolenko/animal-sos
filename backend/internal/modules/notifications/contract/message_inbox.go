package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// MessageInbox removes the delivered inbox notice for one moderated message event.
type MessageInbox interface {
	RemoveCaseMessageNotice(ctx context.Context, eventID value.ID) error
}
