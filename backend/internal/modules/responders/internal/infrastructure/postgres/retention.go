package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Retention(pool *pgxpool.Pool) func(context.Context) error {
	return sqlc.New(pool).PruneResponderRequestKeys
}
