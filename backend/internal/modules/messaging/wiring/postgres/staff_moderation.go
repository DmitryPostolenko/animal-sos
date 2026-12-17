package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	adapter "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffModeration joins the transaction that already locked the case and message.
func StaffModeration(tx pgx.Tx) contract.ModerationTarget { return adapter.BindModeration(tx) }
