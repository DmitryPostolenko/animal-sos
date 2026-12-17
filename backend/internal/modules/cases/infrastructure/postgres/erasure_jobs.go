package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ErasureJobs struct{ tx pgx.Tx }

func BindErasureJobs(tx pgx.Tx) ErasureJobs { return ErasureJobs{tx: tx} }

func (s ErasureJobs) QueueErasureReviewTask(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, `INSERT INTO public.operator_tasks (region_id,case_id,kind,dispatch_generation,due_at)
			SELECT region_id,id,'account_deletion_review',dispatch_generation,clock_timestamp()
			FROM public.cases WHERE id=$1 ON CONFLICT DO NOTHING`, pgtype.UUID(id))
	return err
}

func (s ErasureJobs) RetireCaseJobsForErasure(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.outbox_jobs j SET status='superseded',lease_until=NULL,lease_token=NULL,last_error_code='GRANT_OR_EVENT_STALE'
		FROM public.case_events e WHERE e.id=j.event_id AND e.case_id=$1 AND j.status IN ('pending','leased','failed')`, pgtype.UUID(id))
	return err
}
