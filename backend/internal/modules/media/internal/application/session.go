package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	ErrBusy              = errors.New("media operation in progress")
	ErrInvalid           = errors.New("validation failed")
	ErrMissing           = errors.New("not found")
	ErrReadOnly          = errors.New("service read only")
	ErrExpired           = errors.New("upload expired")
	ErrQuota             = errors.New("media quota exceeded")
	ErrReused            = errors.New("idempotency key reused")
	ErrUnavailableObject = errors.New("upload incomplete")
	ErrSlowDown          = errors.New("rate limited")

	ErrMediaNotReady    = errors.New("media not ready")
	ErrWarningRequired  = errors.New("access denied")
	ErrConflictingGrant = errors.New("request in progress")
)

const MaxUploadBytes = domain.MaxUploadBytes

type NewID func() value.ID
type Session interface {
	Session(context.Context, identity.Credentials) (identity.Session, error)
}

type Work[S Session] func(context.Context, func(context.Context, S) error) error

func Authorized[T Session](ctx context.Context, work Work[T], c identity.Credentials, run func(context.Context, T, identity.Session) error) error {
	return work(ctx, func(ctx context.Context, s T) error {
		v, err := s.Session(ctx, c)
		if err != nil {
			return err
		}
		if !v.Account.Valid || !v.Family.Valid {
			return identity.ErrRequired
		}
		return run(ctx, s, v)
	})
}

type Counter interface {
	Count(context.Context, []byte) (int, error)
	Reserve(context.Context, []byte) error
}

type Limits struct{ Key [32]byte }

func (s Limits) Digest(domain string, data []byte) []byte {
	m := hmac.New(sha256.New, s.Key[:])
	m.Write([]byte(domain))
	m.Write([]byte{0})
	m.Write(data)
	return m.Sum(nil)
}

func (l Limits) Rate(ctx context.Context, r Counter, id value.ID, op string, limit int) error {
	scope := l.Digest("media-rate-"+op, id.Bytes[:])
	count, err := r.Count(ctx, scope)
	if err != nil {
		return err
	}
	if count >= limit {
		return ErrSlowDown
	}
	return r.Reserve(ctx, scope)
}
