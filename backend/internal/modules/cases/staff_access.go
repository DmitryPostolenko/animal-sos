package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres/staff"
	"github.com/jackc/pgx/v5"
)

func StaffCases(tx pgx.Tx) contract.CaseAccess { return staff.Bind(tx) }
