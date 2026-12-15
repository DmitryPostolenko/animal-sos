package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// CaseErasureInbox removes only the case-scoped inbox during erasure intake.
type CaseErasureInbox interface {
	ClearCaseNotifications(ctx context.Context, caseID value.ID) error
}
