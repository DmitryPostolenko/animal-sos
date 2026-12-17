package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type MessageJobs struct{ tx pgx.Tx }

func BindMessageJobs(tx pgx.Tx) MessageJobs { return MessageJobs{tx: tx} }

func (s MessageJobs) SupersedeCaseMessage(ctx context.Context, eventID value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.outbox_jobs
		SET status='superseded',lease_until=NULL,lease_token=NULL,last_error_code='GRANT_OR_EVENT_STALE'
		WHERE event_id=$1 AND kind='case_message' AND status IN ('pending','leased','failed')`, pgtype.UUID(eventID))
	return err
}
