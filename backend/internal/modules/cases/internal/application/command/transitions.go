package command

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func applyMobileLifecycle(
	ctx context.Context, r LifecycleStore, current Locked, actor value.ID,
	operation string, command LifecycleInput, at time.Time,
) (LifecycleReference, error) {

	var ref LifecycleReference
	grant, err := r.Grant(ctx, command.CaseID, actor)
	if err != nil {
		return ref, err
	}
	state := domain.Case{Status: current.Status, Version: current.Version}
	assigned := state.Assigned()
	assigneeAction := operation == Progress || (operation == Complete && assigned)
	if assigneeAction {
		if !assigned || !grant.AssignmentID.Valid {
			return ref, contract.ErrAssignmentDenied
		}
		ref.AssignmentID = grant.AssignmentID
	} else if !grant.Reporter {
		return ref, contract.ErrAssignmentDenied
	}
	store := r.Transition(command.CaseID, actor, ref.AssignmentID, at)
	if operation == Progress {
		return ref, caseDomainProblem(RecordProgress(ctx, store, state, command.Version, command.Event))
	}
	if err := state.CheckVersion(command.Version); err != nil {
		return ref, caseDomainProblem(err)
	}
	if state.Terminal() != (operation == ReopenRequest) {
		return ref, contract.ErrTransition
	}
	var closure domain.Closure
	switch operation {
	case Complete:
		closure, err = domain.Complete(command.Outcome, command.Note)
	case Cancel:
		if assigned {
			ref.ReviewID, err = store.QueueReview(ctx, command.Version, "cancel_requested", command.Reason, command.Note)
			return ref, err
		}
		closure, err = domain.Cancel(command.Reason, command.Note, false)
	case ReopenRequest:
		ref.ReviewID, err = store.QueueReview(ctx, command.Version, "reopen_requested", command.Reason, command.Note)
		return ref, err
	default:
		return ref, contract.ErrTransition
	}
	if err != nil {
		return ref, caseDomainProblem(err)
	}
	return ref, caseDomainProblem(store.Close(ctx, closure, value.ID{}))
}

func lifecycleResponse(ctx context.Context, r LifecycleStore, id, actor value.ID, operation string, ref LifecycleReference) (model.LifecycleResult, error) {
	if ref.AssignmentID.Valid {
		view, err := r.Participant(ctx, id, actor, ref.AssignmentID)
		if err == nil || !errors.Is(err, contract.ErrNotFound) {
			return view, err
		}
		closed, err := query.FormerAssignment(ctx, r, id, actor)
		if err != nil && !errors.Is(err, contract.ErrNotFound) {
			return nil, err
		}
		if err == nil && closed.AssignmentID == ref.AssignmentID {
			return closed.Case, nil
		}
		if operation == Complete {
			return nil, contract.ErrNotFound
		}
		public, err := r.Public(ctx, id)
		if err == nil && public == nil {
			return nil, contract.ErrNotFound
		}
		return public, err
	}
	reporter, err := r.Participant(ctx, id, actor, value.ID{})
	if err != nil || !ref.ReviewID.Valid {
		return reporter, err
	}
	return r.Review(ctx, ref.ReviewID, id, actor)
}
