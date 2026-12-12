package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Account  func(pgx.Tx) identity.ActiveAccount
	Coverage func(pgx.Tx) geo.Coverage
}

type Store struct {
	tx       pgx.Tx
	q        *sqlc.Queries
	account  identity.ActiveAccount
	coverage geo.Coverage
}

func (s Store) Account(ctx context.Context, credentials identity.Credentials) (value.ID, error) {
	return s.account(ctx, credentials)
}

func Bind(tx pgx.Tx) Store { return Store{tx: tx, q: sqlc.New(tx)} }

func Work[S any](pool *pgxpool.Pool, deps Dependencies, limitLocks bool, ports func(Store) S) application.Work[S] {
	return func(ctx context.Context, run func(context.Context, S) error) error {
		err := unitofwork.Run(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			if limitLocks {
				if _, err := dbtx.SetLockTimeout(ctx, tx); err != nil {
					return err
				}
			}
			s := Bind(tx)
			s.account = deps.Account(tx)
			s.coverage = deps.Coverage(tx)
			return run(ctx, ports(s))
		})
		var lock *pgconn.PgError
		if errors.As(err, &lock) && lock.Code == "55P03" {
			return contract.ErrInProgress
		}
		return err
	}
}

func timestamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
func optionalStamp(t time.Time) pgtype.Timestamptz {
	if t.IsZero() {
		return pgtype.Timestamptz{}
	}
	return timestamp(t)
}

func (s Store) Clock(ctx context.Context) (time.Time, error) {
	at, err := s.q.CasePublicationClock(ctx)
	return at.Time, err
}
