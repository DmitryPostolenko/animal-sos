package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) StoreSession(ctx context.Context, v command.Session) (value.ID, error) {
	id, err := s.q.CreateIdentitySession(ctx, sqlc.CreateIdentitySessionParams{
		FamilyID: pgtype.UUID(v.Family), AccessDigest: v.AccessDigest, RefreshDigest: v.RefreshDigest,
		AccessExpiresAt: stamp(v.AccessExpiresAt), RefreshExpiresAt: stamp(v.RefreshExpiresAt),
	})
	return value.ID(id), err
}

func (s Store) RefreshOwner(ctx context.Context, digest []byte) (value.ID, error) {
	return reference(s.q.FindIdentityRefreshOwner(ctx, digest))
}

func (s Store) LockRefresh(ctx context.Context, digest []byte) (command.Parent, error) {
	r, err := s.q.LockIdentityRefresh(ctx, digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return command.Parent{}, nil
	}
	if err != nil {
		return command.Parent{}, err
	}
	return command.Parent{ID: value.ID(r.ID), Family: value.ID(r.FamilyID), Grant: domain.Refresh{
		ExpiresAt: r.RefreshExpiresAt.Time, Consumed: r.ConsumedAt.Valid, Revoked: r.RevokedAt.Valid, AttemptDigest: r.AttemptDigest,
	}}, nil
}

func (s Store) KeyUsed(ctx context.Context, id value.ID, attempt []byte, at time.Time) (bool, error) {
	return s.q.IdentityRefreshKeyInUse(ctx, sqlc.IdentityRefreshKeyInUseParams{FamilyID: pgtype.UUID(id), AttemptDigest: attempt, Now: stamp(at)})
}

func (s Store) Consume(ctx context.Context, id value.ID, attempt []byte, at time.Time) error {
	return s.q.ConsumeIdentityRefresh(ctx, sqlc.ConsumeIdentityRefreshParams{ID: pgtype.UUID(id), AttemptDigest: attempt, ConsumedAt: stamp(at)})
}

func (s Store) SaveReplay(ctx context.Context, b command.Binding, data []byte, expires time.Time) error {
	return s.q.CreateIdentityRefreshReplay(ctx, sqlc.CreateIdentityRefreshReplayParams{
		FamilyID: pgtype.UUID(b.Family), ParentID: pgtype.UUID(b.Parent), ChildID: pgtype.UUID(b.Child),
		AttemptDigest: b.Attempt, Ciphertext: data, ExpiresAt: stamp(expires),
	})
}

func (s Store) Replay(ctx context.Context, id value.ID, at time.Time) (*command.Replay, error) {
	row, err := s.q.FindIdentityRefreshReplay(ctx, sqlc.FindIdentityRefreshReplayParams{ParentID: pgtype.UUID(id), Now: stamp(at)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.Replay{Child: value.ID(row.ChildID), Ciphertext: row.Ciphertext}, nil
}
