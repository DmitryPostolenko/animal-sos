package notifications

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// CaseErasureInbox joins the caller's intake transaction without provider access.
func CaseErasureInbox(tx pgx.Tx) contract.CaseErasureInbox {
	return postgres.BindCaseErasureInbox(tx)
}
