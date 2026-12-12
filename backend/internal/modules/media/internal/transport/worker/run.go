package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/job"
)

type Runner struct {
	Process   job.Process
	Cleanup   job.Cleanup
	Retention job.Retention
}

func (s Runner) Run(ctx context.Context, logger *slog.Logger) {

	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	var nextHousekeeping time.Time
	for ctx.Err() == nil {
		if time.Now().After(nextHousekeeping) {
			if err := job.Prune(ctx, s.Retention); err != nil && ctx.Err() == nil {
				logger.Error("media retention sweep failed")
			}
			nextHousekeeping = time.Now().Add(time.Minute)
		}
		worked, err := s.Process.Next(ctx)
		cleaned, cleanErr := s.Cleanup.Next(ctx)
		if (err != nil || cleanErr != nil) && ctx.Err() == nil {
			logger.Error("private media worker operation failed")
		}
		if err == nil && cleanErr == nil && (worked || cleaned) {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
		}
	}
}
