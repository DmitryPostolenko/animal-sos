package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// AccountStatusWriter applies an approved lifecycle status to the account
// already locked by Staff. Revocation effects and commit remain transactional.
type AccountStatusWriter interface {
	ChangeAccountStatus(ctx context.Context, change AccountStatusChange) error
}

type AccountStatusChange struct {
	AccountID value.ID
	Status    string
	RegionID  value.ID
}
