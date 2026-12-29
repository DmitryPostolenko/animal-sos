package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffStore interface {
	AwardStore
	Transitions
	EligibilityStore
	Active(context.Context, value.ID) (ContactGrant, error)
}

type Staff struct{ Store StaffStore }

func (s Staff) LockPair(ctx context.Context, id, actor value.ID) error {
	return s.Store.LockPair(ctx, id, actor)
}

func (s Staff) Appoint(ctx context.Context, input contract.StaffAssignment) error {
	at, err := s.Store.Clock(ctx)
	if err != nil {
		return err
	}
	cmd := Appoint{
		Case: domain.Case{Status: input.Status, Version: input.Version}, ExpectedVersion: input.ExpectedVersion,
		Actor: input.ActorID.Bytes, Responder: input.ResponderID.Bytes, Replace: input.Replace,
	}
	return caseDomainProblem(cmd.Execute(ctx, s.Store.Assignments(input.CaseID, at)))
}

// Transition assumes that scope, receipt and ordered case locks are held by the caller.
func (s Staff) Transition(ctx context.Context, cmd contract.StaffLifecycle) error {
	source, target := cmd.Source, cmd.Target
	active, err := s.Store.Active(ctx, source.ID)
	if err != nil {
		return err
	}
	state := domain.Case{Status: source.Status, Version: source.Version}
	other := domain.Case{Status: target.Status, Version: target.Version}
	if err := state.CheckStaffAction(cmd.Action, active.ID.Valid, source.ExpectedVersion, other, target.ExpectedVersion); err != nil {
		return caseDomainProblem(err)
	}
	at, err := s.Store.Clock(ctx)
	if err != nil {
		return err
	}
	store := s.Store.Transition(source.ID, cmd.Actor, active.ID, at)
	var closure domain.Closure
	var duplicate value.ID
	switch cmd.Action {
	case "release":
		change := domain.RequestedRelease(cmd.Reason)
		change.Initiator = domain.StaffRelease
		return releaseLocked(ctx, s.Store, source.ID, active.ID, cmd.Actor, change, at)
	case "progress":
		return caseDomainProblem(RecordProgress(ctx, store, state, source.ExpectedVersion, cmd.Event))
	case "reopen":
		return store.Reopen(ctx)
	case "merge":
		closure, err = domain.Cancel("duplicate", "", true)
		duplicate = target.ID
	case "cancel":
		closure, err = domain.Cancel(cmd.CancelReason, "", true)
	case "complete":
		closure, err = domain.Complete(cmd.Outcome, cmd.Note)
	default:
		return contract.ErrTransition
	}
	if err != nil {
		return caseDomainProblem(err)
	}
	closure.EndReason = cmd.Action
	if err := store.Close(ctx, closure, duplicate); err != nil {
		return caseDomainProblem(err)
	}
	if cmd.Action != "merge" {
		return nil
	}
	return s.Store.Transition(target.ID, cmd.Actor, value.ID{}, at).TouchMergeTarget(ctx, target.Status)
}
