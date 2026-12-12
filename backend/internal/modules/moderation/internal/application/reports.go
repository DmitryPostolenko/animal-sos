package application

import (
	"context"
	"crypto/hmac"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/domain"
)

// ReportStore holds the current account and target locks. Replays must pass
// authorization again, but do not count as a fresh submission.
type ReportStore interface {
	Authorize(context.Context) error
	Previous(context.Context) (digest []byte, found bool, err error)
	Replay(context.Context) error
	Submit(context.Context) error
	Appeal(context.Context) error
	Record(context.Context) error
}

func Apply(ctx context.Context, store ReportStore, operation string, digest []byte) error {
	if err := store.Authorize(ctx); err != nil {
		return err
	}
	previous, found, err := store.Previous(ctx)
	if err != nil {
		return err
	}
	if found {
		if !hmac.Equal(previous, digest) {
			return domain.ErrReused
		}
		return store.Replay(ctx)
	}
	switch operation {
	case "submit":
		err = store.Submit(ctx)
	case "appeal":
		err = store.Appeal(ctx)
	default:
		return domain.ErrConflict
	}
	if err != nil {
		return err
	}
	return store.Record(ctx)
}
