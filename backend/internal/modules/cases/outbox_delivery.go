package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// WorkerOutboxDelivery binds case-outbox operations to the original delivery transaction.
func WorkerOutboxDelivery(tx pgx.Tx) contract.OutboxDeliveryOperations {
	return postgres.BindOutboxDelivery(tx)
}
