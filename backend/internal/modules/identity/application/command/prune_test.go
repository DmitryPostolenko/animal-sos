package command

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type expiry struct{ steps []string }

func (r *expiry) PruneReplays(context.Context) error {
	r.steps = append(r.steps, "replays")
	return nil
}
func (r *expiry) PruneChallenges(context.Context) error {
	r.steps = append(r.steps, "challenges")
	return outage
}
func (r *expiry) PruneRateEvents(context.Context) error {
	r.steps = append(r.steps, "events")
	return nil
}
func (r *expiry) PruneSessions(context.Context) error {
	r.steps = append(r.steps, "sessions")
	return nil
}
func (r *expiry) PruneFamilies(context.Context) error {
	r.steps = append(r.steps, "families")
	return nil
}

func TestRetention(t *testing.T) {
	r := new(expiry)
	if !errors.Is(Prune(t.Context(), r), outage) || !slices.Equal(r.steps, []string{"replays", "challenges", "events", "sessions", "families"}) {
		t.Fatal("pruning hid a failure or stopped before orphan cleanup")
	}
}
