package media

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffModeration binds the Media write to the existing Staff transaction.
// The database operation does not require an object-store adapter.
func StaffModeration(tx pgx.Tx) contract.ModerationWriter { return postgres.BindModeration(tx) }
