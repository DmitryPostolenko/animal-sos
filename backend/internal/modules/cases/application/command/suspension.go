package command

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type SuspensionStore interface {
	LockSuspensionCases(context.Context, value.ID) ([]contract.SuspensionCase, error)
	Clock(context.Context) (time.Time, error)
	Assignment(context.Context, value.ID) (value.ID, error)
	Handoff(context.Context, value.ID) error
}

type Suspension struct {
	Store   SuspensionStore
	Revoker contract.Revoker
}

func (s Suspension) LockCases(ctx context.Context, target value.ID) ([]contract.SuspensionCase, error) {
	return s.Store.LockSuspensionCases(ctx, target)
}

func (s Suspension) Coordinate(ctx context.Context, actor value.ID, authorized []value.ID) error {
	at, err := s.Store.Clock(ctx)
	if err != nil {
		return err
	}
	for _, id := range authorized {
		assignment, err := s.Store.Assignment(ctx, id)
		if err != nil && !errors.Is(err, value.ErrMissing) {
			return err
		}
		if assignment.Valid {
			if err := s.Revoker.Revoke(ctx, id, assignment, actor, contract.ParticipantSuspended, at); err != nil {
				return err
			}
		} else if err := s.Store.Handoff(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
