package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// CaseErasureInbox clears an inbox within erasure intake using the requested case or recipient scope.
type CaseErasureInbox interface {
	ClearCaseNotifications(ctx context.Context, caseID value.ID) error
	ClearRecipientNotifications(ctx context.Context, recipientID value.ID) error
}
