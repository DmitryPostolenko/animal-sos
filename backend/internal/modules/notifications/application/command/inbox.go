package command

import (
	"context"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type InboxStore interface {
	application.Account
	MarkRead(ctx context.Context, actor, id value.ID) (bool, error)
	// RecordReply returns the first reply, or an empty string if no current grant exists.
	RecordReply(ctx context.Context, actor, id value.ID, reply string) (string, error)
}

type Inbox struct{ Work application.Work[InboxStore] }

func (s Inbox) Reply(ctx context.Context, c identity.Credentials, id value.ID, reply string) error {
	if !id.Valid || (reply != "still_active" && reply != "need_help") {
		return application.ErrInvalid
	}
	return application.Authorized(ctx, s.Work, c, func(ctx context.Context, r InboxStore, actor value.ID) error {
		recorded, err := r.RecordReply(ctx, actor, id, reply)
		if err != nil {
			return err
		}
		switch recorded {
		case "":
			return application.ErrMissing
		case reply:
			return nil
		default:
			return application.ErrReplied
		}
	})
}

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
