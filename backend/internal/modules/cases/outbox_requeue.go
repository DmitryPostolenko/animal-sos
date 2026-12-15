package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffOutboxRequeue uses the existing Staff transaction and its parent lock.
func StaffOutboxRequeue(tx pgx.Tx) contract.OutboxRequeuer { return postgres.BindOutboxRequeue(tx) }
