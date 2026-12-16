package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/infrastructure/postgres/staff"
	"github.com/jackc/pgx/v5"
)

func StaffJobs(tx pgx.Tx) contract.Jobs { return staff.Bind(tx) }
