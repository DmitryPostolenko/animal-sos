package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) AccessOwner(ctx context.Context, digest []byte) (value.ID, error) {
	return reference(s.q.FindIdentityAccessOwner(ctx, digest))
}

func (s Store) LockAccount(ctx context.Context, id value.ID) (application.Account, error) {
	row, err := s.q.LockIdentityAccount(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Account{}, nil
	}
	return application.Account{ID: value.ID(row.ID), Status: row.Status}, err
}

func (s Store) CurrentFamily(ctx context.Context, digest []byte, at time.Time) (value.ID, error) {
	return reference(s.q.CheckIdentityAccess(ctx, sqlc.CheckIdentityAccessParams{AccessDigest: digest, Now: stamp(at)}))
}

func (s Store) ActiveDevice(ctx context.Context, account, family value.ID) (value.ID, error) {
	return reference(s.q.ReadActiveInstallation(ctx, sqlc.ReadActiveInstallationParams{FamilyID: pgtype.UUID(family), AccountID: pgtype.UUID(account)}))
}

func (s Store) FindOrCreate(ctx context.Context, email, locale string) (application.Account, error) {
	row, err := s.q.FindOrCreateIdentityAccount(ctx, sqlc.FindOrCreateIdentityAccountParams{Email: email, Locale: locale})
	return application.Account{ID: value.ID(row.ID), Status: row.Status}, err
}

func (s Store) Accept(ctx context.Context, id value.ID, v application.Versions, at time.Time) error {
	return s.q.RecordIdentityDocuments(ctx, sqlc.RecordIdentityDocumentsParams{AccountID: pgtype.UUID(id), TermsVersion: v.Terms, PrivacyVersion: v.Privacy, AcceptedAt: stamp(at)})
}

func (s Store) CreateFamily(ctx context.Context, account, device value.ID) (value.ID, error) {
	id, err := s.q.CreateIdentityFamily(ctx, sqlc.CreateIdentityFamilyParams{AccountID: pgtype.UUID(account), DeviceID: pgtype.UUID(device)})
	return value.ID(id), err
}

func (s Store) RevokeAll(ctx context.Context, id value.ID, at time.Time) error {
	if err := s.q.RevokeIdentityFamiliesForAccount(ctx, sqlc.RevokeIdentityFamiliesForAccountParams{AccountID: pgtype.UUID(id), RevokedAt: stamp(at)}); err != nil {
		return err
	}
	return s.q.DeleteIdentityReplaysForAccount(ctx, pgtype.UUID(id))
}

func (s Store) Revoke(ctx context.Context, id value.ID, at time.Time) error {
	if err := s.q.RevokeIdentityFamily(ctx, sqlc.RevokeIdentityFamilyParams{ID: pgtype.UUID(id), RevokedAt: stamp(at)}); err != nil {
		return err
	}
	return s.q.DeleteIdentityReplayForFamily(ctx, pgtype.UUID(id))
}
