package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
)

type Milestones interface {
	Recorded(context.Context, string) (bool, error)
	Append(context.Context, domain.Milestone) error
}

// RecordProgress requires a current assignment grant. A mobile retry can
// recover a recorded milestone across revisions. Staff commands already
// checked their expected version before entering this operation.
func RecordProgress(ctx context.Context, store Milestones, state domain.Case, expected int64, event string) error {
	if !state.Assigned() {
		return domain.ErrTransition
	}
	milestone, err := domain.Progress(state.Status, event)
	if err != nil {
		return err
	}
	found, err := store.Recorded(ctx, event)
	if err != nil || found {
		return err
	}
	if err := state.CheckVersion(expected); err != nil {
		return err
	}
	return store.Append(ctx, milestone)
}
