package messaging

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// ErasureHistory binds chat cursor invalidation to the caller's transaction.
func ErasureHistory(tx pgx.Tx) contract.ErasureHistoryWriter { return postgres.BindErasureHistory(tx) }
