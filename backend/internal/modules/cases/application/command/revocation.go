package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type RevokeStore interface {
	ReleaseLocked(context.Context, value.ID, value.ID, value.ID, domain.Release, time.Time) error
}

type GrantRef struct{ CaseID, AssignmentID value.ID }

type EligibilityStore interface {
	RevokeStore
	AssignedCases(context.Context, value.ID) ([]value.ID, error)
	Incompatible(context.Context, value.ID, []value.ID) ([]GrantRef, error)
	RetireRestoredHolds(context.Context, []value.ID) error
	Clock(context.Context) (time.Time, error)
}

func releaseLocked(ctx context.Context, r RevokeStore, id, assignment, actor value.ID, change domain.Release, at time.Time) error {
	if !assignment.Valid {
		return contract.ErrAssignmentChanged
	}
	return caseDomainProblem(r.ReleaseLocked(ctx, id, assignment, actor, change, at))
}

func revoke(ctx context.Context, r RevokeStore, id, assignment, actor value.ID, cause domain.Revocation, at time.Time) error {
	change, err := cause.Release()
	if err != nil {
		return caseDomainProblem(err)
	}
	return releaseLocked(ctx, r, id, assignment, actor, change, at)
}

func (s Staff) Revoke(ctx context.Context, id, assignment, actor value.ID, cause contract.Revocation, at time.Time) error {
	var reason domain.Revocation
	switch cause {
	case contract.VisibilityModerated:
		reason = domain.Hidden
	case contract.ParticipantSuspended:
		reason = domain.Suspended
	case contract.DeletionRequested:
		reason = domain.Deletion
	default:
		return contract.ErrTransition
	}
	return revoke(ctx, s.Store, id, assignment, actor, reason, at)
}

func (s Staff) RevokeIncompatible(ctx context.Context, responder, actor value.ID) error {
	ids, err := s.Store.AssignedCases(ctx, responder)
	if err != nil || len(ids) == 0 {
		return err
	}
	// A review can also restore access without replacing the assignment.
	if err := s.Store.RetireRestoredHolds(ctx, ids); err != nil {
		return err
	}
	// Recheck under the locks. A release may have won the race.
	refs, err := s.Store.Incompatible(ctx, responder, ids)
	if err != nil || len(refs) == 0 {
		return err
	}
	at, err := s.Store.Clock(ctx)
	if err != nil {
		return err
	}
	for _, ref := range refs {
		if err := revoke(ctx, s.Store, ref.CaseID, ref.AssignmentID, actor, domain.EligibilityLost, at); err != nil {
			return err
		}
	}
	return nil
}
