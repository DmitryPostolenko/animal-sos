package command

import (
	"context"
	"errors"
)

type Retention interface {
	PruneReplays(context.Context) error
	PruneChallenges(context.Context) error
	PruneRateEvents(context.Context) error
	PruneSessions(context.Context) error
	PruneFamilies(context.Context) error
}

// Prune continues after isolated failures. Remove expired replay data before
// consumed credentials and remove empty families last.
func Prune(ctx context.Context, r Retention) error {
	return errors.Join(
		r.PruneReplays(ctx),
		r.PruneChallenges(ctx),
		r.PruneRateEvents(ctx),
		r.PruneSessions(ctx),
		r.PruneFamilies(ctx),
	)
}
