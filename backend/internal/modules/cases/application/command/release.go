package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/domain"
)

type ReleaseStore interface {
	Active(context.Context) (*domain.Assignment, error)
	Release(ctx context.Context, assignment, actor domain.ID, change domain.Release) error
}

type Release struct {
	Case            domain.Case
	ExpectedVersion int64
	Actor           domain.ID
	Listed          bool
	Reason          string
}

func (cmd Release) Execute(ctx context.Context, store ReleaseStore) (domain.ID, error) {
	active, err := store.Active(ctx)
	if err != nil {
		return domain.ID{}, err
	}
	if err := cmd.Case.CheckRelease(active, cmd.Actor, cmd.Listed, cmd.ExpectedVersion); err != nil {
		return domain.ID{}, err
	}
	change := domain.RequestedRelease(cmd.Reason)
	change.Initiator = domain.ResponderRelease
	if err := store.Release(ctx, active.ID, cmd.Actor, change); err != nil {
		return domain.ID{}, err
	}
	return active.ID, nil
}
