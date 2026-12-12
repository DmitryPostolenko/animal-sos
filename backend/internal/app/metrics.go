package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/app/internal/postgres"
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
	var retentionDue, retentionLag int64
	var outboxLag, retrying, failed, pushAttempts, pushFailed, mediaFailed, unassignedAge int64
	err := postgres.Workload(ctx, pool).Scan(&outboxLag, &retrying, &failed, &pushAttempts, &pushFailed, &mediaFailed, &retentionDue, &retentionLag, &unassignedAge)
	if err != nil {
		return err
	}
	logger.Info("workload", "outbox_lag_seconds", outboxLag, "outbox_retrying", retrying, "outbox_failed", failed,
		"retention_cases_due", retentionDue, "oldest_retention_overdue_seconds", retentionLag,
		"retained_push_attempts", pushAttempts, "push_failed", pushFailed, "media_failed", mediaFailed, "oldest_unassigned_dispatch_seconds", unassignedAge)
	return nil
}
