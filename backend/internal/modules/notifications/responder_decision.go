package notifications

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

func ResponderDecisionNotices(tx pgx.Tx) contract.RecordResponderDecision {
	inbox := postgres.BindResponderDecisionInbox(tx)
	return func(ctx context.Context, notice contract.ResponderDecisionNotice) error {
		return command.RecordResponderDecision(ctx, inbox, notice)
	}
}
