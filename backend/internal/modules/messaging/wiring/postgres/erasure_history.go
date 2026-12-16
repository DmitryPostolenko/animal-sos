package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	adapter "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// ErasureHistory binds chat cursor invalidation to the caller's transaction.
func ErasureHistory(tx pgx.Tx) contract.ErasureHistoryWriter { return adapter.BindErasureHistory(tx) }
