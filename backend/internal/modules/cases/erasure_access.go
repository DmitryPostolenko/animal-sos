package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// ErasureAccess binds case hiding to the caller's intake transaction.
func ErasureAccess(tx pgx.Tx) contract.ErasureAccessWriter { return postgres.BindErasureAccess(tx) }
