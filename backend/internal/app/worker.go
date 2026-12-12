package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications"
	"github.com/jackc/pgx/v5/pgxpool"
)

func RunWorker(args []string) int {
	if len(args) == 1 && (args[0] == "replay-deletion-journal" || args[0] == "seal-deletion-journal") {
		if err := runJournalRecovery(args[0]); err != nil {
			loggerFor(Worker).Error(err.Error())
			return 1
		}
		return 0
	}
	return run(Worker, args, configureWorker)
}

func configureWorker(ctx context.Context, p *process) error {
	journal, err := openDeletionJournal()
	if err != nil {
		return err
	}
	pool, logger := p.pool, p.logger
	erasure := deletion.New(pool, journal)
	p.jobs = append(p.jobs,
		func(ctx context.Context) { pruneExpiredRequests(ctx, pool, sqlc.New(pool), logger) },
		func(ctx context.Context) { runDeletionWorker(ctx, erasure, p.cfg.deletionEnabled, logger) },
	)
	return configureDelivery(ctx, p)
}

func configureDelivery(ctx context.Context, p *process) error {
	if !p.cfg.deliveryEnabled {
		return nil
	}
	p.jobs = append(p.jobs, func(ctx context.Context) {
		notifications.RunWorkerWithThresholds(ctx, p.pool, p.logger, p.cfg.responseThresholds)
	})
	if p.cfg.pushMode == "off" {
		return nil
	}
	_, codec, err := loadDeviceCodec()
	if err != nil {
		return err
	}
	provider, err := notifications.NewPushProvider(ctx, p.cfg.pushMode, p.cfg.fcmProject)
	if err != nil {
		return errors.New("failed to initialize configured push provider")
	}
	p.jobs = append(p.jobs, func(ctx context.Context) {
		notifications.RunPushWorker(ctx, p.pool, p.logger, codec, provider)
	})
	return nil
}

func pruneExpiredRequests(ctx context.Context, pool *pgxpool.Pool, queries *sqlc.Queries, logger *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			probe, cancel := context.WithTimeout(ctx, time.Second)
			err := errors.Join(identity.Prune(probe, queries), admin.Prune(probe, pool), moderation.Prune(probe, pool), queries.PruneGeocodingLimits(probe), queries.PruneCaseRequestKeys(probe), queries.PruneResponderRequestKeys(probe), queries.PruneCaseLifecycleRequests(probe), queries.PruneBlockRequests(probe), queries.ExpirePushBindings(probe, nil))
			cancel()
			if err != nil && ctx.Err() == nil {
				logger.Warn("credential and request retention cleanup failed")
			}
		}
	}
}
