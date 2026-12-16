// Package postgres binds the Moderation capability to PostgreSQL.
package postgres

import (
	"context"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(db *pgxpool.Pool, auth func(pgx.Tx) identity.Access, key [32]byte) *moderation.Module {
	return moderation.New(application.Reports{Key: key, Work: postgres.Within(db, auth)})
}

func Prune(ctx context.Context, db *pgxpool.Pool) error {
	return postgres.PruneRequests(ctx, db)
}
