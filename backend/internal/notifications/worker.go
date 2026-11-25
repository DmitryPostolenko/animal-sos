package notifications

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	workerBatchSize = 16
	maxAttempts     = 5
	leaseSeconds    = 30
)

var errLeaseLost = errors.New("notification lease expired")

// Claim only inbox work. Staff reviews and operator handoffs have their own consumers.
var inboxJobKinds = []string{
	"evaluate_case_dispatch", "evaluate_case_response", "case_assigned", "case_assignment_released", "case_message",
	"case_progress", "case_location_changed", "case_updated", "case_completed", "case_cancelled",
}

// RunWorker polls the persistent outbox until the process context is cancelled.
func RunWorker(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	RunWorkerWithThresholds(ctx, pool, logger, defaultResponseThresholds)
}

func RunWorkerWithThresholds(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, thresholds ResponseThresholds) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		count, err := ProcessBatchWithThresholds(ctx, pool, thresholds)
		if err != nil && ctx.Err() == nil {
			// A database error can contain a failing row, including private data.
			logger.Error("notification outbox processing failed")
		}
		notices, noticeErr := ProcessModerationNotices(ctx, pool)
		if noticeErr != nil && ctx.Err() == nil {
			logger.Error("moderation inbox processing failed")
		}
		if (err == nil && count == workerBatchSize) || (noticeErr == nil && notices == workerBatchSize) {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Claim acquires leases in one short database statement. Expired final attempts
// become failed even if the previous process crashed before recording its error.
func Claim(ctx context.Context, pool *pgxpool.Pool, limit int32) ([]sqlc.ClaimNotificationJobsRow, error) {
	return sqlc.New(pool).ClaimNotificationJobs(ctx, sqlc.ClaimNotificationJobsParams{
		Kinds: inboxJobKinds, BatchSize: min(max(limit, 0), workerBatchSize),
		MaxAttempts: maxAttempts, LeaseSeconds: leaseSeconds,
	})
}

// ProcessBatch attempts each claimed job independently so one failed delivery
// cannot roll back notifications for other cases.
func ProcessBatch(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	return ProcessBatchWithThresholds(ctx, pool, defaultResponseThresholds)
}

func ProcessBatchWithThresholds(ctx context.Context, pool *pgxpool.Pool, thresholds ResponseThresholds) (int, error) {
	jobs, err := Claim(ctx, pool, workerBatchSize)
	if err != nil {
		return 0, err
	}
	q := sqlc.New(pool)
	var batchErr error
	for _, job := range jobs {
		if ctx.Err() != nil {
			return len(jobs), ctx.Err()
		}
		if err := deliverWithThresholds(ctx, pool, job, thresholds); err != nil {
			retryErr := q.RetryNotificationJob(ctx, sqlc.RetryNotificationJobParams{
				ID: job.ID, LeaseToken: job.LeaseToken, MaxAttempts: maxAttempts,
				DelayMs: retryDelayMillis(job.ID, job.Attempts),
			})
			batchErr = errors.Join(batchErr, err, retryErr)
		}
	}
	return len(jobs), errors.Join(batchErr, signalStalledCases(ctx, pool, thresholds))
}

// Deliver inserts all permitted inbox entries and acknowledges their job in
// one transaction. Losing the fence discards the entire transaction.
func Deliver(ctx context.Context, pool *pgxpool.Pool, job sqlc.ClaimNotificationJobsRow) error {
	return deliverWithThresholds(ctx, pool, job, defaultResponseThresholds)
}

func deliverWithThresholds(ctx context.Context, pool *pgxpool.Pool, job sqlc.ClaimNotificationJobsRow, thresholds ResponseThresholds) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		// Block and assignment mutations take the case lock before touching jobs.
		if _, err := q.LockNotificationCase(ctx, job.EventID); err != nil {
			return err
		}
		event, err := q.ReadFencedNotification(ctx, sqlc.ReadFencedNotificationParams{
			ID: job.ID, EventID: job.EventID, LeaseToken: job.LeaseToken,
		})
		if err != nil {
			return err
		}

		current, err := deliverEvent(ctx, q, job, event, thresholds)
		if err != nil {
			return err
		}
		status := "done"
		if !current {
			status = "superseded"
		}
		n, err := q.FinishNotificationJob(ctx, sqlc.FinishNotificationJobParams{
			ID: job.ID, LeaseToken: job.LeaseToken, Outcome: status,
		})
		if err == nil && n == 0 {
			return errLeaseLost
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, errLeaseLost) {
		return nil
	}
	return err
}

func deliverEvent(ctx context.Context, q *sqlc.Queries, job sqlc.ClaimNotificationJobsRow, event sqlc.ReadFencedNotificationRow, thresholds ResponseThresholds) (bool, error) {
	switch event.Kind {
	case "evaluate_case_dispatch":
		if !event.CurrentDispatch {
			return false, nil
		}
		if event.Evaluated {
			return true, nil
		}
		return true, dispatchAndObserve(ctx, q, job.EventID, event, thresholds)
	case "evaluate_case_response":
		if !event.CurrentDispatch || !event.DueAt.Valid {
			return false, nil
		}
		// A restored acknowledged job cannot issue a second, different signal if eligibility changed later.
		if event.ResponseSignaled {
			return true, nil
		}
		return true, evaluateResponse(ctx, q, event)
	}

	noticeType := "case_status_changed"
	switch event.Kind {
	case "case_assigned":
		noticeType = "responder_assigned"
	case "case_assignment_released":
		noticeType = "responder_released"
	case "case_message":
		noticeType = "case_message_received"
	case "case_location_changed":
		noticeType = "case_location_changed"
	}
	return q.DeliverParticipantNotifications(ctx, sqlc.DeliverParticipantNotificationsParams{
		JobID: job.ID, NoticeType: noticeType,
	})
}

// Stable per-job jitter spreads retries across the second half of each
// exponential window. Bounded arithmetic also handles restored legacy rows.
func retryDelayMillis(id pgtype.UUID, attempt int32) int32 {
	window := int32(1000) << (min(max(attempt, 1), 7) - 1)
	half := min(window, 60000) / 2
	seed := binary.BigEndian.Uint32(id.Bytes[:4])
	return half + int32(seed%uint32(half+1))
}
