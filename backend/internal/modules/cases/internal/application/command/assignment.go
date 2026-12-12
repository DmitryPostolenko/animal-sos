// Package command coordinates case commands within the caller's locked transaction.
package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
)

// Assignments is bound to one locked case. The caller owns commit so the
// receipt, current projection and any staff audit use the same transaction.
type Assignments interface {
	Eligible(context.Context, domain.ID) (bool, error)
	Active(context.Context) (*domain.Assignment, error)
	Award(context.Context, Award) (domain.ID, error)
}

type Award struct {
	Actor, Responder domain.ID
	Previous         *domain.Assignment
}

type Claim struct {
	Case                   domain.Case
	ExpectedVersion        int64
	Responder              domain.ID
	Listed, ReportsEnabled bool
}

func (cmd Claim) Execute(ctx context.Context, store Assignments) (domain.ID, error) {
	if !cmd.Listed || !cmd.Case.VisibleForClaim() {
		return domain.ID{}, domain.ErrHidden
	}
	if err := requireEligible(ctx, store, cmd.Responder); err != nil {
		return domain.ID{}, err
	}
	active, err := store.Active(ctx)
	if err != nil {
		return domain.ID{}, err
	}
	if err := cmd.Case.CheckClaim(cmd.ExpectedVersion, active); err != nil {
		return domain.ID{}, err
	}
	if !cmd.ReportsEnabled {
		return domain.ID{}, domain.ErrReadOnly
	}
	return store.Award(ctx, Award{Actor: cmd.Responder, Responder: cmd.Responder})
}

type Appoint struct {
	Case             domain.Case
	ExpectedVersion  int64
	Actor, Responder domain.ID
	Replace          bool
}

func (cmd Appoint) Execute(ctx context.Context, store Assignments) error {
	active, err := store.Active(ctx)
	if err != nil {
		return err
	}
	if err := cmd.Case.CheckAppointment(cmd.ExpectedVersion, cmd.Responder, cmd.Replace, active); err != nil {
		return err
	}
	if err := requireEligible(ctx, store, cmd.Responder); err != nil {
		return err
	}
	_, err = store.Award(ctx, Award{Actor: cmd.Actor, Responder: cmd.Responder, Previous: active})
	return err
}

func requireEligible(ctx context.Context, store Assignments, responder domain.ID) error {
	allowed, err := store.Eligible(ctx, responder)
	if err != nil {
		return err
	}
	if !allowed {
		return domain.ErrIneligible
	}
	return nil
}
