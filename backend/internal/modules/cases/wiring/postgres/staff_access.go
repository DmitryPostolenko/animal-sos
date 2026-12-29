package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/infrastructure/postgres/staff"
	"github.com/jackc/pgx/v5"
)

func StaffCases(tx pgx.Tx, thresholds contract.ResponseThresholds) contract.CaseAccess {
	return staff.BindAccess(tx, thresholds)
}

// StaffSuspension joins the existing Staff status-change transaction.
func StaffSuspension(tx pgx.Tx) contract.SuspensionCoordination {
	return command.Suspension{Store: staff.Bind(tx), Revoker: Bind(tx)}
}
