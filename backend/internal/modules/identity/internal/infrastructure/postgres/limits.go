package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
)

func (s Store) LockScope(ctx context.Context, key int64) error {
	return s.q.LockIdentityRateScope(ctx, key)
}

func (s Store) WindowStart(ctx context.Context, key []byte, at time.Time, offset int32) (time.Time, error) {
	v, err := s.q.IdentityRateWindowStart(ctx, sqlc.IdentityRateWindowStartParams{ScopeKey: key, WindowStart: stamp(at), EventOffset: offset})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	return v.Time, err
}

func (s Store) ResendAt(ctx context.Context, key []byte) (time.Time, error) {
	v, err := s.q.LatestIdentityChallengeResend(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !v.Valid {
		return time.Time{}, nil
	}
	return v.Time, err
}

func (s Store) AddEvent(ctx context.Context, key []byte, at time.Time) error {
	return s.q.AddIdentityRateEvent(ctx, sqlc.AddIdentityRateEventParams{ScopeKey: key, CreatedAt: stamp(at)})
}
