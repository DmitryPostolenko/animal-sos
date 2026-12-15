package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WorkerOutboxLeases executes claim and retry directly on the worker pool.
func WorkerOutboxLeases(pool *pgxpool.Pool) contract.OutboxLeaseQueue {
	return postgres.NewOutboxLeases(pool)
}
