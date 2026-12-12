package command

import (
	"context"
	"errors"
)

type Expiry interface {
	PruneCaseRequestKeys(context.Context) error
	PruneCaseLifecycleRequests(context.Context) error
	PruneBlockRequests(context.Context) error
}

// The three receipt sets are independent. Preserve every failure.
func Prune(ctx context.Context, r Expiry) error {
	return errors.Join(r.PruneCaseRequestKeys(ctx), r.PruneCaseLifecycleRequests(ctx), r.PruneBlockRequests(ctx))
}
