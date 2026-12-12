package application

import "context"

type Expiry interface {
	PrunePending(context.Context) error
	PruneSessions(context.Context) error
	PruneRoleRequests(context.Context) error
	PruneDirectoryRequests(context.Context) error
	PruneMediaGrants(context.Context) error
}

// A failed step defers the rest of this sweep to the next tick.
func Prune(ctx context.Context, r Expiry) error {
	for _, step := range []func(context.Context) error{
		r.PrunePending, r.PruneSessions, r.PruneRoleRequests, r.PruneDirectoryRequests, r.PruneMediaGrants,
	} {
		if err := step(ctx); err != nil {
			return err
		}
	}
	return nil
}
