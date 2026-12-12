package retention

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

type Task func(context.Context) error
type Sweep []Task

func (s Sweep) Once(ctx context.Context) error {
	var failures error
	for _, task := range s {
		failures = errors.Join(failures, task(ctx))
	}
	return failures
}
func (s Sweep) Run(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			probe, cancel := context.WithTimeout(ctx, time.Second)
			err := s.Once(probe)
			cancel()
			if err != nil && ctx.Err() == nil {
				logger.Warn("credential and request retention cleanup failed")
			}
		}
	}
}
