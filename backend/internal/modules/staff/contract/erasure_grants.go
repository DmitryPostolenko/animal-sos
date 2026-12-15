package contract

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// ErasureGrants retires all active Workforce grants for one departing account.
type ErasureGrants interface {
	RevokeAccountGrants(context.Context, value.ID) error
}
