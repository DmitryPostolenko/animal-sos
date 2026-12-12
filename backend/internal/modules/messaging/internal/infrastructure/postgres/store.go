package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	q       *sqlc.Queries
	account identity.ActiveAccount
	lock    cases.LockForMessage
}

func Work[T application.Access](pool *pgxpool.Pool, account func(pgx.Tx) identity.ActiveAccount, lock func(pgx.Tx) cases.LockForMessage, ports func(Store) T) application.Work[T] {
	return func(ctx context.Context, fn func(context.Context, T) error) error {
		err := unitofwork.Run(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			store := Store{q: sqlc.New(tx), account: account(tx)}
			if lock != nil {
				if _, err := dbtx.SetLockTimeout(ctx, tx); err != nil {
					return err
				}
				store.lock = lock(tx)
			}
			return fn(ctx, ports(store))
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			return application.ErrBusy
		}
		return err
	}
}

func History(tx pgx.Tx) query.Reader { return Store{q: sqlc.New(tx)} }
func (s Store) Account(ctx context.Context, c identity.Credentials) (value.ID, error) {
	return s.account(ctx, c)
}

func (s Store) LockSender(ctx context.Context, key int64) error {
	return s.q.LockMessageSender(ctx, key)
}

func (s Store) LockCase(ctx context.Context, id value.ID) error {
	err := s.lock(ctx, id)
	if errors.Is(err, cases.ErrNotFound) {
		return application.ErrMissing
	}
	return err
}

func (s Store) LockRead(ctx context.Context, id value.ID) error {
	_, err := s.q.LockMessageCaseForRead(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ErrMissing
	}
	return err
}

func (s Store) Grant(ctx context.Context, id, actor value.ID) (application.Grant, error) {
	row, err := s.q.ReadCaseMessageGrant(ctx, sqlc.ReadCaseMessageGrantParams{CaseID: pgtype.UUID(id), ActorID: pgtype.UUID(actor)})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.Grant{}, application.ErrMissing
	}
	return application.Grant{AssignmentID: value.ID(row.AssignmentID), ResponderID: value.ID(row.ResponderID), Reporter: row.Reporter, Revision: row.ChatModerationRevision}, err
}
