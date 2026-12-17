package application

import (
	"context"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Work runs an operation with the requested ports bound to one transaction.
type Work[S any] func(context.Context, func(context.Context, S) error) error

type Accounts interface {
	Account(context.Context, identity.Credentials) (value.ID, error)
}

// Execute authenticates before any access check and discards uncommitted results.
func Execute[S Accounts, R any](ctx context.Context, work Work[S], credentials identity.Credentials, required bool, run func(context.Context, S, value.ID) (R, error)) (R, error) {
	var result R
	err := work(ctx, func(ctx context.Context, store S) error {
		var actor value.ID
		var err error
		if required || credentials.Supplied() {
			actor, err = store.Account(ctx, credentials)
			if err != nil {
				return err
			}
			if !actor.Valid {
				return identity.ErrRequired
			}
		}
		result, err = run(ctx, store, actor)
		return err
	})
	if err != nil {
		var zero R
		return zero, err
	}
	return result, nil
}

type Cursor interface {
	Encode(string, any) string
	Decode(string, string, any) bool
}

type Digest func(string, []byte) []byte
