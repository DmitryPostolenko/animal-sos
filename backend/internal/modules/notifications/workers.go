package notifications

import (
	"context"
	"log/slog"
	"time"

	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/infrastructure/provider"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/transport/worker"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/moderationprojection"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Lease = job.Lease
type ResponseThresholds = job.ResponseThresholds
type PushMessage = domain.PushMessage
type PushResult = domain.PushResult
type PushProvider = application.PushProvider
type RecordingPushProvider = provider.RecordingPushProvider

func NewPushProvider(ctx context.Context, mode, project string) (PushProvider, error) {
	return provider.NewPushProvider(ctx, mode, project)
}

func Outbox(pool *pgxpool.Pool, leases casecontract.OutboxLeaseQueue, caseOps func(pgx.Tx) casecontract.OutboxDeliveryOperations, marker moderationprojection.DeliveredUpdate) job.Outbox {
	queue := postgres.NewProjectionQueue(pool, marker)
	return job.Outbox{
		Claimer: leases, Retrier: leases, Work: queue.Work(caseOps), Queue: queue,
		Thresholds: ResponseThresholds{Urgent: 15 * time.Minute, Standard: time.Hour},
	}
}

func Push(pool *pgxpool.Pool, codec *DeviceTokenCodec, sender PushProvider) job.Push {
	return job.Push{Queue: postgres.NewQueue(pool), Provider: sender, Open: codec.Open}
}

func RunWorker(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, thresholds ResponseThresholds, leases casecontract.OutboxLeaseQueue, caseOps func(pgx.Tx) casecontract.OutboxDeliveryOperations, marker moderationprojection.DeliveredUpdate) {
	outbox := Outbox(pool, leases, caseOps, marker)
	outbox.Thresholds = thresholds
	worker.Run(ctx, logger, outbox)
}

func RunPushWorker(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, codec *DeviceTokenCodec, sender PushProvider) {
	worker.RunPush(ctx, logger, Push(pool, codec, sender))
}

func Retention(pool *pgxpool.Pool) func(context.Context) error {
	return postgres.NewQueue(pool).ExpireBindings
}
