package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	q *sqlc.Queries
	identity.Access
}

func Work[T any](pool *pgxpool.Pool, auth func(pgx.Tx) identity.Access, ports func(Store) T) application.Work[T] {
	return func(ctx context.Context, fn func(context.Context, T) error) error {
		err := unitofwork.Run(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			return fn(ctx, ports(Store{q: sqlc.New(tx), Access: auth(tx)}))
		})
		var e *pgconn.PgError
		if errors.As(err, &e) && e.Code == "55P03" {
			return application.ErrBusy
		}
		return err
	}
}

func (s Store) Lock(ctx context.Context, digest []byte) error {
	return s.q.LockPushTokenDigest(ctx, digest)
}

func (s Store) Expire(ctx context.Context, digest []byte) error {
	return s.q.ExpirePushBindings(ctx, digest)
}

func (s Store) Register(ctx context.Context, user identity.Session, platform, locale string, cipher, digest []byte) (command.Binding, error) {
	row, err := s.q.RegisterPushDevice(ctx, sqlc.RegisterPushDeviceParams{
		AccountID: pgtype.UUID(user.Account), FamilyID: pgtype.UUID(user.Family), DeviceID: pgtype.UUID(user.Device),
		Platform: platform, Locale: locale, TokenCipher: cipher, TokenDigest: digest,
	})
	if err != nil {
		var e *pgconn.PgError
		if errors.As(err, &e) && e.Code == "23505" && e.ConstraintName == "push_devices_active_token" {
			return command.Binding{}, application.ErrBound
		}
		return command.Binding{}, err
	}
	return command.Binding{ID: value.ID(row.ID), DeviceID: value.ID(row.DeviceID), Platform: row.Platform, Locale: row.Locale, UpdatedAt: row.UpdatedAt.Time.UTC()}, nil
}

func (s Store) Disable(ctx context.Context, actor, id value.ID) (bool, error) {
	n, err := s.q.DisableOwnedPushDevice(ctx, sqlc.DisableOwnedPushDeviceParams{ID: pgtype.UUID(id), AccountID: pgtype.UUID(actor)})
	return n != 0, err
}
