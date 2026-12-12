package postgres

import (
	"context"
)

func (s Store) PruneReplays(ctx context.Context) error { return s.q.DeleteExpiredIdentityReplays(ctx) }

func (s Store) PruneChallenges(ctx context.Context) error {
	return s.q.DeleteExpiredIdentityChallenges(ctx)
}

func (s Store) PruneRateEvents(ctx context.Context) error {
	return s.q.DeleteExpiredIdentityRateEvents(ctx)
}

func (s Store) PruneSessions(ctx context.Context) error {
	return s.q.DeleteExpiredIdentitySessions(ctx)
}

func (s Store) PruneFamilies(ctx context.Context) error { return s.q.DeleteEmptyIdentityFamilies(ctx) }
