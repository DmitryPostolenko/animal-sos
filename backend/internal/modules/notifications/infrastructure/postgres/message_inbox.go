package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type MessageInbox struct{ tx pgx.Tx }

func BindMessageInbox(tx pgx.Tx) MessageInbox { return MessageInbox{tx: tx} }

func (s MessageInbox) RemoveCaseMessageNotice(ctx context.Context, eventID value.ID) error {
	_, err := s.tx.Exec(ctx, "DELETE FROM public.in_app_notifications WHERE event_id=$1 AND type='case_message_received'", pgtype.UUID(eventID))
	return err
}
