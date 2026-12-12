package deletion

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/infrastructure/postgres/staff"
	"github.com/jackc/pgx/v5"
)

func StaffRequests(tx pgx.Tx) contract.Requests { return staff.Bind(tx) }
