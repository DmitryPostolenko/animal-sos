package notifications

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// CaseMessageInbox joins the caller's transaction without accessing delivery providers.
func CaseMessageInbox(tx pgx.Tx) contract.MessageInbox { return postgres.BindMessageInbox(tx) }
