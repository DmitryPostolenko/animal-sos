package staff

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// ErasureGrants binds grant retirement to the caller's intake transaction.
func ErasureGrants(tx pgx.Tx) contract.ErasureGrants { return postgres.BindErasureGrants(tx) }
