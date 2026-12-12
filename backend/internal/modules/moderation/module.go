package moderation

import (
	"context"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/infrastructure/postgres"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/transport/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(db *pgxpool.Pool, auth func(pgx.Tx) identity.Access, key [32]byte) *transport.Service {
	return &transport.Service{Reports: application.Reports{Key: key, Work: postgres.Within(db, auth)}}
}

func Prune(ctx context.Context, db *pgxpool.Pool) error {
	_, err := postgres.PruneRequests(ctx, db)
	return err
}
