package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Retention(pool *pgxpool.Pool) func(context.Context) error {
	q := sqlc.New(pool)
	return func(ctx context.Context) error {
		return errors.Join(q.PruneCaseRequestKeys(ctx), q.PruneCaseLifecycleRequests(ctx), q.PruneBlockRequests(ctx))
	}
}
