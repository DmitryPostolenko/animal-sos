package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffGrantTarget uses the existing Staff transaction, without opening a new unit of work.
func StaffGrantTarget(tx pgx.Tx) contract.StaffGrantTargetReader {
	return postgres.BindStaffGrantTargets(tx)
}
