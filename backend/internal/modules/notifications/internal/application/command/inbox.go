package command

import (
	"context"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type InboxStore interface {
	application.Account
	MarkRead(ctx context.Context, actor, id value.ID) (bool, error)
}

type Inbox struct{ Work application.Work[InboxStore] }

func (s Inbox) MarkRead(ctx context.Context, c identity.Credentials, id value.ID) error {
	return application.Authorized(ctx, s.Work, c, func(ctx context.Context, r InboxStore, actor value.ID) error {
		ok, err := r.MarkRead(ctx, actor, id)
		if err != nil {
			return err
		}
		if !ok {
			return application.ErrMissing
		}
		return nil
	})
}
