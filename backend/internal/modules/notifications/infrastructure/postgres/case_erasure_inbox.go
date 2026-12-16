package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type CaseErasureInbox struct{ tx pgx.Tx }

func BindCaseErasureInbox(tx pgx.Tx) CaseErasureInbox { return CaseErasureInbox{tx: tx} }

func (s CaseErasureInbox) ClearCaseNotifications(ctx context.Context, caseID value.ID) error {
	_, err := s.tx.Exec(ctx, "DELETE FROM public.in_app_notifications WHERE case_id=$1", pgtype.UUID(caseID))
	return err
}

func (s CaseErasureInbox) ClearRecipientNotifications(ctx context.Context, recipientID value.ID) error {
	_, err := s.tx.Exec(ctx, `DELETE FROM public.in_app_notifications WHERE recipient_id=$1`, pgtype.UUID(recipientID))
	return err
}
