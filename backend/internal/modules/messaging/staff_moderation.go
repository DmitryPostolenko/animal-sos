package messaging

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// StaffModeration joins the transaction that already locked the case and message.
func StaffModeration(tx pgx.Tx) contract.ModerationWriter { return postgres.BindModeration(tx) }
