package application

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity/internal/domain"
)

type SessionPair struct {
	AccessToken      string    `json:"access_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

// SessionStore is bound to the account and family already locked by the caller.
type SessionStore interface {
	Rotate(context.Context) (SessionPair, error)
	Replay(context.Context) (SessionPair, error)
	Revoke(context.Context) error
}

var ErrInvalidRefresh = errors.New("invalid refresh")

func Refresh(ctx context.Context, store SessionStore, action domain.RefreshAction) (SessionPair, error) {
	switch action {
	case domain.Rotate:
		return store.Rotate(ctx)
	case domain.Replay:
		return store.Replay(ctx)
	case domain.Revoke:
		if err := store.Revoke(ctx); err != nil {
			return SessionPair{}, err
		}
	}
	return SessionPair{}, ErrInvalidRefresh
}
