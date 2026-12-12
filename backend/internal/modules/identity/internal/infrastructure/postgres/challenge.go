package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Invalidate(ctx context.Context, key []byte, purpose string, at time.Time) error {
	if purpose == "deletion_mobile" || purpose == "deletion_web" {
		return s.q.InvalidatePriorDeletionProof(ctx, sqlc.InvalidatePriorDeletionProofParams{EmailKey: key, Purpose: purpose, InvalidatedAt: stamp(at)})
	}
	return s.q.InvalidateIdentityChallenges(ctx, sqlc.InvalidateIdentityChallengesParams{EmailKey: key, InvalidatedAt: stamp(at)})
}

func (s Store) SaveChallenge(ctx context.Context, c command.Challenge) error {
	return s.q.CreateIdentityChallenge(ctx, sqlc.CreateIdentityChallengeParams{
		ID: pgtype.UUID(c.ID), Email: c.Email, Locale: c.Locale, EmailKey: c.EmailKey, Purpose: c.Purpose, DeletionAccountID: pgtype.UUID(c.Account),
		CodeDigest: c.CodeDigest, CreatedAt: stamp(c.CreatedAt), ExpiresAt: stamp(c.ExpiresAt), ResendAfter: stamp(c.ResendAfter),
	})
}

func (s Store) LockChallenge(ctx context.Context, id value.ID, purpose string) (*command.StoredProof, error) {
	row, err := s.q.LockIdentityChallenge(ctx, sqlc.LockIdentityChallengeParams{ID: pgtype.UUID(id), Purpose: purpose})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.StoredProof{Email: row.Email, Locale: row.Locale, Proof: domain.Proof{
		Consumed: row.ConsumedAt.Valid, Invalidated: row.InvalidatedAt.Valid, Attempts: row.Attempts, ExpiresAt: row.ExpiresAt.Time, Digest: row.CodeDigest,
	}}, nil
}

func (s Store) CountFailure(ctx context.Context, id value.ID) error {
	return s.q.CountIdentityChallengeAttempt(ctx, pgtype.UUID(id))
}

func (s Store) ConsumeChallenge(ctx context.Context, id value.ID, at time.Time) error {
	return s.q.ConsumeIdentityChallenge(ctx, sqlc.ConsumeIdentityChallengeParams{ID: pgtype.UUID(id), ConsumedAt: stamp(at)})
}

func (s Store) WebRecipient(ctx context.Context, email string) (value.ID, error) {
	return reference(s.q.LockWebDeletionRecipient(ctx, email))
}

func (s Store) Address(ctx context.Context, id value.ID) (string, string, error) {
	row, err := s.q.ReadDeletionAddress(ctx, pgtype.UUID(id))
	return row.Email, row.Locale, err
}

func (s Store) RateDevice(ctx context.Context, digest []byte) (value.ID, error) {
	id, err := s.q.ReadDeletionRateDevice(ctx, digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return value.ID{}, contract.ErrRequired
	}
	return value.ID(id), err
}

func (s Store) ProofOwner(ctx context.Context, id value.ID, purpose string, expected value.ID) (value.ID, error) {
	return reference(s.q.LockDeletionProofOwner(ctx, sqlc.LockDeletionProofOwnerParams{
		ChallengeID: pgtype.UUID(id), Purpose: purpose, ExpectedAccount: pgtype.UUID(expected),
	}))
}
