package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrBootstrapEmail      = application.ErrBootstrapEmail
	ErrBootstrapAccount    = application.ErrBootstrapAccount
	ErrBootstrapAlreadyRun = application.ErrBootstrapAlreadyRun
)

func Bootstrap(ctx context.Context, db *pgxpool.Pool, address string) error {
	u := postgres.Unit{Pool: db}
	setup := application.Bootstrap{Work: postgres.Within(u, func(s postgres.Store) application.BootstrapStore { return s })}
	return setup.Grant(ctx, address)
}

func Prune(ctx context.Context, pool *pgxpool.Pool) error {
	return application.Prune(ctx, postgres.Expiry{Pool: pool})
}
