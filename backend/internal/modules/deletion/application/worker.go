package application

import (
	"context"
	"time"
)

type CleanupQueue interface {
	Attempt(context.Context, func(context.Context, CleanupStore, bool) error) (bool, error)
	PruneAudit(context.Context) error
	PruneCase(context.Context) (bool, error)
}

type Worker struct{ Queue CleanupQueue }

func (s Worker) ProcessCleanup(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return s.Queue.Attempt(ctx, Advance)
}

// Limit time spent away from the journal and explicit deletion requests.
// Commit each case separately so an interrupted sweep retains its progress.
const retentionBatchSize = 16

func (s Worker) PruneRetention(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := s.Queue.PruneAudit(ctx); err != nil {
		return err
	}
	for range retentionBatchSize {
		found, err := s.Queue.PruneCase(ctx)
		if err != nil || !found {
			return err
		}
	}
	return nil
}
