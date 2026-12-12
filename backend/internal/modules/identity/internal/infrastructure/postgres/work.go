package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ q *sqlc.Queries }

func New(db sqlc.DBTX) Store { return Store{q: sqlc.New(db)} }

func Work[S any](db *pgxpool.Pool, ports func(Store) S) application.Work[S] {
	return func(ctx context.Context, run func(context.Context, S) error) error {
		return unitofwork.Run(ctx, db, func(ctx context.Context, tx pgx.Tx) error {
			err := run(ctx, ports(New(tx)))

			if application.CommitDenial(err) {
				return unitofwork.CommitDenial(err)
			}
			return err
		})
	}
}

func stamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Valid: true, Time: t.UTC().Truncate(time.Microsecond)}
}

func reference(id pgtype.UUID, err error) (value.ID, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return value.ID{}, nil
	}
	return value.ID(id), err
}
