package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffModeration binds the Media target to the existing Staff transaction.
// The database operation does not require an object-store adapter.
func StaffModeration(tx pgx.Tx) contract.ModerationTarget { return postgres.BindModeration(tx) }
