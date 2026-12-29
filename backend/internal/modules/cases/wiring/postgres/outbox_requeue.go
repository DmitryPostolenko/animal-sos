package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffOutboxRequeue uses the existing Staff transaction and its parent lock.
func StaffOutboxRequeue(tx pgx.Tx) contract.OutboxRequeuer { return postgres.BindOutboxRequeue(tx) }

func RegionCoordination(tx pgx.Tx) contract.RegionCoordination { return postgres.BindOutboxRequeue(tx) }
