package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

func ResponderDecisionNotices(tx pgx.Tx) contract.RecordResponderDecision {
	inbox := postgres.BindResponderDecisionInbox(tx)
	return func(ctx context.Context, notice contract.ResponderDecisionNotice) error {
		return command.RecordResponderDecision(ctx, inbox, notice)
	}
}
