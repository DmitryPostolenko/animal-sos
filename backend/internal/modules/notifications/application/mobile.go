package application

import (
	"context"
	"errors"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	ErrInvalid      = errors.New("invalid inbox request")
	ErrInstallation = errors.New("different installation")
	ErrBound        = errors.New("token already bound")
	ErrMissing      = errors.New("notification or device not found")
	ErrReplied      = errors.New("outreach reply already recorded")
	ErrBusy         = errors.New("device update in progress")
	ErrUnavailable  = errors.New("notification service unavailable")
)

type Account interface {
	Account(context.Context, identity.Credentials) (value.ID, error)
}

type Work[T any] func(context.Context, func(context.Context, T) error) error

func Authorized[T Account](ctx context.Context, work Work[T], c identity.Credentials, run func(context.Context, T, value.ID) error) error {
	return work(ctx, func(ctx context.Context, r T) error {
		id, err := r.Account(ctx, c)
		if err != nil {
			return err
		}
		if !id.Valid {
			return identity.ErrRequired
		}
		return run(ctx, r, id)
	})
}
