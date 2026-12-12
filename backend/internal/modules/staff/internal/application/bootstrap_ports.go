package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type BootstrapStore interface {
	AuditorStore
	CheckBootstrap(ctx context.Context) (bool, error)
	FindOwner(ctx context.Context, email string) (value.ID, error)
	GrantOwner(ctx context.Context, accountID value.ID) (value.ID, error)
	LockRoleChanges(ctx context.Context) error
	RecordBootstrap(ctx context.Context) error
}
