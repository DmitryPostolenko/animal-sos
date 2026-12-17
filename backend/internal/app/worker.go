package app

import (
	"context"
	"errors"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	deletion "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/wiring/postgres"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/wiring/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/wiring/postgres"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	responders "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/wiring/postgres"
	staff "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/retention"
)

func RunWorker(args []string) int {
	if len(args) == 1 && (args[0] == "replay-deletion-journal" || args[0] == "seal-deletion-journal") {
		if err := runJournalRecovery(args[0]); err != nil {
			loggerFor(config.Worker).Error(err.Error())
			return 1
		}
		return 0
	}
	return run(config.Worker, args, configureWorker)
}

func configureWorker(ctx context.Context, p *process) error {
	journal, err := openDeletionJournal(p.cfg.Journal)
	if err != nil {
		return err
	}
	pool, logger := p.pool, p.logger
	erasure := deletion.New(pool, journal, cases.Revocations, cases.ErasureJobs, notifications.CaseErasureInbox, staff.ErasureGrants, media.Erasure, identity.ErasureStatus, cases.ErasureAccess, messaging.ErasureHistory, media.ErasureCleanupTracking(), cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), cases.ErasureSenderOutboxDelete())
	sweep := retention.Sweep{
		func(ctx context.Context) error { return identity.Prune(ctx, pool) },
		func(ctx context.Context) error { return staff.Prune(ctx, pool) },
		func(ctx context.Context) error { return moderation.Prune(ctx, pool) },
		geo.Retention(pool), cases.Retention(pool), responders.Retention(pool), notifications.Retention(pool),
	}
	p.jobs = append(p.jobs,
		func(ctx context.Context) { sweep.Run(ctx, logger) },
		func(ctx context.Context) { runDeletionWorker(ctx, erasure, p.cfg.DeletionEnabled, logger) },
	)
	return configureDelivery(ctx, p)
}

func configureDelivery(ctx context.Context, p *process) error {
	if !p.cfg.DeliveryEnabled {
		return nil
	}
	p.jobs = append(p.jobs, func(ctx context.Context) {
		notifications.RunWorker(ctx, p.pool, p.logger, notifications.ResponseThresholds(p.cfg.ResponseThresholds),
			cases.WorkerOutboxLeases(p.pool), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker())
	})
	if p.cfg.PushMode == "off" {
		return nil
	}
	codec, err := newDeviceCodec(p.cfg.DeviceKey)
	if err != nil {
		return err
	}
	provider, err := notifications.NewPushProvider(ctx, p.cfg.PushMode, p.cfg.FCMProject)
	if err != nil {
		return errors.New("failed to initialize configured push provider")
	}
	p.jobs = append(p.jobs, func(ctx context.Context) {
		notifications.RunPushWorker(ctx, p.pool, p.logger, codec, provider)
	})
	return nil
}
