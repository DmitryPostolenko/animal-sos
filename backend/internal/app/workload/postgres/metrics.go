package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Counters struct {
	OutboxLag, Retrying, Failed               int64
	PushAttempts, PushFailed, MediaFailed     int64
	RetentionDue, RetentionLag, UnassignedAge int64
}

func Workload(ctx context.Context, pool *pgxpool.Pool) (Counters, error) {
	return scanCounters(pool.QueryRow(ctx, `SELECT
  coalesce(extract(epoch FROM greatest(interval '0', statement_timestamp() - min(available_at) FILTER (WHERE status='pending')))::bigint, 0),
  count(*) FILTER (WHERE attempts > 0 AND status='pending'), count(*) FILTER (WHERE status='failed'),
  (SELECT coalesce(sum(attempts), 0) FROM public.outbound_push_jobs),
  (SELECT count(*) FROM public.outbound_push_jobs WHERE status='failed'),
  (SELECT count(*) FROM public.case_media WHERE processing_state='failed'),
  (SELECT count(*) FROM public.cases WHERE closed_at<=statement_timestamp()-interval '90 days' AND private_data_erased_at IS NULL),
  (SELECT coalesce(extract(epoch FROM statement_timestamp()-interval '90 days'-min(closed_at))::bigint, 0)
   FROM public.cases WHERE closed_at<=statement_timestamp()-interval '90 days' AND private_data_erased_at IS NULL),
  (SELECT coalesce(extract(epoch FROM statement_timestamp() - min(e.created_at))::bigint, 0)
   FROM public.cases c JOIN public.case_events e ON e.case_id=c.id
   JOIN public.outbox_jobs j ON j.event_id=e.id AND j.kind='evaluate_case_dispatch'
   AND j.dispatch_generation=c.dispatch_generation WHERE c.status='open' AND c.visibility='listed')
 FROM public.outbox_jobs`))
}

func scanCounters(row pgx.Row) (Counters, error) {
	var c Counters
	if err := row.Scan(&c.OutboxLag, &c.Retrying, &c.Failed, &c.PushAttempts, &c.PushFailed, &c.MediaFailed, &c.RetentionDue, &c.RetentionLag, &c.UnassignedAge); err != nil {
		return Counters{}, err
	}
	return c, nil
}
