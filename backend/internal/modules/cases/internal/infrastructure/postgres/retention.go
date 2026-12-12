package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Retention(pool *pgxpool.Pool) func(context.Context) error {
	q := sqlc.New(pool)
	return func(ctx context.Context) error {
		return command.Prune(ctx, q)
	}
}
