package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WorkerOutboxClaim executes the atomic lease statement directly on the worker pool.
func WorkerOutboxClaim(pool *pgxpool.Pool) contract.OutboxClaimer {
	return postgres.NewOutboxClaims(pool)
}
