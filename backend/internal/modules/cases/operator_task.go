package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffTaskResolution joins the transaction that already locked the task.
func StaffTaskResolution(tx pgx.Tx) contract.OperatorTaskResolver {
	return postgres.BindOperatorTaskResolution(tx)
}
