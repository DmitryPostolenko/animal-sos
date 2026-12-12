package notifications

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func RunPushWorker(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, codec *DeviceTokenCodec, provider PushProvider) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		processed, err := ProcessPushJob(ctx, pool, codec, provider)
		if err != nil && ctx.Err() == nil {
			logger.Error("push queue processing failed")
		}
		if processed && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ProcessPushJob claims one delivery at a time. A slow provider cannot use
// up the leases for other deliveries. Every SQL call here is autocommitted.
func ProcessPushJob(ctx context.Context, pool *pgxpool.Pool, codec *DeviceTokenCodec, provider PushProvider) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	q := sqlc.New(pool)
	job, err := q.ClaimNextPushJob(ctx, sqlc.ClaimNextPushJobParams{MaxAttempts: maxAttempts, LeaseSeconds: leaseSeconds})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil || job.Status != "leased" {
		return err == nil, err
	}
	target, err := q.ReadLivePushTarget(ctx, sqlc.ReadLivePushTargetParams{ID: job.ID, LeaseToken: job.LeaseToken})
	result := PushResult{Code: "STALE_TARGET"}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return true, err
	default:
		token, err := codec.Open(target.AccountID, target.DeviceID, target.TokenCipher)
		message := PushMessage{NotificationID: target.NotificationID.String(), Type: target.Type,
			Locale: target.Locale, ExpiresAt: job.ExpiresAt.Time}
		if target.CaseID.Valid {
			message.CaseID = target.CaseID.String()
		}
		result = application.Deliver(ctx, provider, message, token, err)
	}
	outcome, code, delay := pushOutcome(job, result)
	return true, q.FinishPushJob(ctx, sqlc.FinishPushJobParams{ID: job.ID, LeaseToken: job.LeaseToken,
		Outcome: outcome, ErrorCode: code, DelayMs: delay.Milliseconds()})
}

func pushOutcome(job sqlc.ClaimNextPushJobRow, result PushResult) (string, string, time.Duration) {
	return domain.PushOutcome(job.ID.Bytes, job.Attempts, result)
}
