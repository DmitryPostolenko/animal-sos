package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// WorkerOutboxAcknowledgement uses the delivery transaction and its existing locks.
func WorkerOutboxAcknowledgement(tx pgx.Tx) contract.OutboxAcknowledger {
	return postgres.BindOutboxAcknowledgement(tx)
}
