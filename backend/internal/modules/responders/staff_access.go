package responders

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/infrastructure/postgres/staff"
	"github.com/jackc/pgx/v5"
)

func StaffApplicants(tx pgx.Tx) contract.Applicants { return staff.Bind(tx) }
