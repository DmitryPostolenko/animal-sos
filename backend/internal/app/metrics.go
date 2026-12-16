package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/app/workload/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

// reportMetrics emits bounded aggregate fields without reading payloads or identifiers.
func reportMetrics(ctx context.Context, service config.Role, pool *pgxpool.Pool, logger *slog.Logger) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			stat := pool.Stat()
			logger.Info("database_pool", "active", stat.AcquiredConns(), "idle", stat.IdleConns(), "limit", stat.MaxConns(), "acquire_waits", stat.EmptyAcquireCount())
			if service == config.Worker {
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
	c, err := postgres.Workload(ctx, pool)
	if err != nil {
		return err
	}
	logger.Info("workload", "outbox_lag_seconds", c.OutboxLag, "outbox_retrying", c.Retrying, "outbox_failed", c.Failed,
		"retention_cases_due", c.RetentionDue, "oldest_retention_overdue_seconds", c.RetentionLag,
		"retained_push_attempts", c.PushAttempts, "push_failed", c.PushFailed, "media_failed", c.MediaFailed, "oldest_unassigned_dispatch_seconds", c.UnassignedAge)
	return nil
}
