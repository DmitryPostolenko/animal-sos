package platform

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// reportMetrics emits bounded aggregate fields without reading payloads or identifiers.
func reportMetrics(ctx context.Context, service Service, pool *pgxpool.Pool, logger *slog.Logger) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			stat := pool.Stat()
			logger.Info("database_pool", "active", stat.AcquiredConns(), "idle", stat.IdleConns(), "limit", stat.MaxConns(), "acquire_waits", stat.EmptyAcquireCount())
			if service == Worker {
				probe, cancel := context.WithTimeout(ctx, 2*time.Second)
				err := reportWorkload(probe, pool, logger)
				cancel()
				if err != nil && ctx.Err() == nil {
					logger.Warn("workload metrics unavailable")
				}
			}
		}
	}
}

func reportWorkload(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	var retentionDue, retentionLag int64
	var outboxLag, retrying, failed, pushAttempts, pushFailed, mediaFailed, unassignedAge int64
	err := pool.QueryRow(ctx, `SELECT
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
 FROM public.outbox_jobs`).Scan(&outboxLag, &retrying, &failed, &pushAttempts, &pushFailed, &mediaFailed, &retentionDue, &retentionLag, &unassignedAge)
	if err != nil {
		return err
	}
	logger.Info("workload", "outbox_lag_seconds", outboxLag, "outbox_retrying", retrying, "outbox_failed", failed,
		"retention_cases_due", retentionDue, "oldest_retention_overdue_seconds", retentionLag,
		"retained_push_attempts", pushAttempts, "push_failed", pushFailed, "media_failed", mediaFailed, "oldest_unassigned_dispatch_seconds", unassignedAge)
	return nil
}
