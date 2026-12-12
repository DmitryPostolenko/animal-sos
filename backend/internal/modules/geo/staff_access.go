package geo

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/internal/infrastructure/postgres/staff"
	"github.com/jackc/pgx/v5"
)

func StaffGeo(tx pgx.Tx) contract.Directory { return staff.Bind(tx) }
