package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/job"
)

func Run(ctx context.Context, logger *slog.Logger, queue job.Outbox) {

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		count, err := queue.Process(ctx)
		if err != nil && ctx.Err() == nil {
			// A database error can contain a failing row, including private data.
			logger.Error("notification outbox processing failed")
		}
		notices, noticeErr := queue.Moderation(ctx)
		if noticeErr != nil && ctx.Err() == nil {
			logger.Error("moderation inbox processing failed")
		}
		if (err == nil && count == job.BatchSize) || (noticeErr == nil && notices == job.BatchSize) {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func RunPush(ctx context.Context, logger *slog.Logger, push job.Push) {

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		processed, err := push.Next(ctx)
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
