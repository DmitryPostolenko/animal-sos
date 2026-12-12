package command

import (
	"context"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Deletions interface {
	application.Session
	LockDeletion(ctx context.Context, id, actor value.ID) (string, error)
	Delete(ctx context.Context, id value.ID) error
}

type Remove struct {
	Work    application.Work[Deletions]
	Enabled bool
}

func (s Remove) Execute(ctx context.Context, c identity.Credentials, id value.ID) error {
	return application.Authorized(ctx, s.Work, c, func(ctx context.Context, r Deletions, user identity.Session) error {
		state, err := r.LockDeletion(ctx, id, user.Account)
		if err != nil || state == "deleted" {
			return err
		}
		if !s.Enabled {
			return application.ErrReadOnly
		}
		return r.Delete(ctx, id)
	})
}
