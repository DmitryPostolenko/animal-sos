package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// ErasureStatus binds account marking to the caller's intake transaction.
func ErasureStatus(tx pgx.Tx) contract.ErasureStatusWriter { return postgres.BindErasureStatus(tx) }
