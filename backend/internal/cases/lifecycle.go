package cases

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	progressCommand      = "progress"
	completeCommand      = "complete"
	cancelCommand        = "cancel"
	reopenRequestCommand = "reopen_request"
)

type lifecycleCommand struct {
	CaseID                       pgtype.UUID
	Version                      int64
	Event, Outcome, Reason, Note string
}

type lifecycleReference struct {
	AssignmentID, ReviewID pgtype.UUID
}

type caseReviewReceipt struct {
	ID        pgtype.UUID `json:"id"`
	CaseID    pgtype.UUID `json:"case_id"`
	Type      string      `json:"type"`
	State     string      `json:"state"`
	CreatedAt time.Time   `json:"created_at"`
}

func (s *service) recordLifecycleCommand(
	ctx context.Context, tx pgx.Tx, current sqlc.LockCaseForAssignmentRow, actor pgtype.UUID,
	operation, key string, command lifecycleCommand, at pgtype.Timestamptz,
) (lifecycleReference, error) {
	q := sqlc.New(tx)
	var ref lifecycleReference
	payload, err := json.Marshal(command)
	if err != nil {
		return ref, err
	}
	keyHash := s.digest("case-lifecycle-key-v1", []byte(operation+"\x00"+key))
	commandHash := s.digest("case-lifecycle-command-v1", payload)
	replay, err := q.FindCaseLifecycleRequest(ctx, sqlc.FindCaseLifecycleRequestParams{
		AccountID: actor, Operation: operation, KeyDigest: keyHash, At: at,
	})
	if err == nil {
		if replay.CaseID != command.CaseID || !hmac.Equal(replay.CommandDigest, commandHash) {
			return ref, keyReused
		}
		return lifecycleReference{AssignmentID: replay.AssignmentID, ReviewID: replay.ReviewRequestID}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ref, err
	}
	if !s.cfg.ReportsEnabled {
		return ref, readOnly
	}
	ref, err = applyMobileLifecycle(ctx, tx, current, actor, operation, command, at)
	if err != nil {
		return ref, err
	}
	err = q.RecordCaseLifecycleRequest(ctx, sqlc.RecordCaseLifecycleRequestParams{
		AccountID: actor, Operation: operation, KeyDigest: keyHash, CommandDigest: commandHash,
		CaseID: command.CaseID, AssignmentID: ref.AssignmentID, ReviewRequestID: ref.ReviewID,
		ExpiresAt: pgtype.Timestamptz{Time: at.Time.Add(caseRequestKeyTTL), Valid: true},
	})
	return ref, err
}

func applyMobileLifecycle(
	ctx context.Context, tx pgx.Tx, current sqlc.LockCaseForAssignmentRow, actor pgtype.UUID,
	operation string, command lifecycleCommand, at pgtype.Timestamptz,
) (lifecycleReference, error) {
	q := sqlc.New(tx)
	var ref lifecycleReference
	grant, err := currentCaseGrant(ctx, q, command.CaseID, actor)
	if err != nil {
		return ref, err
	}
	state := domain.Case{Status: current.Status, Version: current.Version}
	assigned := state.Assigned()
	assigneeAction := operation == progressCommand || (operation == completeCommand && assigned)
	if assigneeAction {
		if !assigned || !grant.AssignmentID.Valid {
			return ref, ErrAssignmentDenied
		}
		ref.AssignmentID = grant.AssignmentID
	} else if !grant.Reporter {
		return ref, ErrAssignmentDenied
	}
	store := postgres.NewLifecycle(tx, command.CaseID, actor, ref.AssignmentID, at)
	if operation == progressCommand {
		return ref, caseDomainProblem(application.RecordProgress(ctx, store, state, command.Version, command.Event))
	}
	if err := state.CheckVersion(command.Version); err != nil {
		return ref, caseDomainProblem(err)
	}
	if state.Terminal() != (operation == reopenRequestCommand) {
		return ref, transitionNotAllowed
	}
	var closure domain.Closure
	switch operation {
	case completeCommand:
		closure, err = domain.Complete(command.Outcome, command.Note)
	case cancelCommand:
		if assigned {
			ref.ReviewID, err = store.QueueReview(ctx, command.Version, "cancel_requested", command.Reason, command.Note)
			return ref, err
		}
		closure, err = domain.Cancel(command.Reason, command.Note, false)
	case reopenRequestCommand:
		ref.ReviewID, err = store.QueueReview(ctx, command.Version, "reopen_requested", command.Reason, command.Note)
		return ref, err
	default:
		return ref, transitionNotAllowed
	}
	if err != nil {
		return ref, caseDomainProblem(err)
	}
	return ref, caseDomainProblem(store.Close(ctx, closure, pgtype.UUID{}))
}

func lifecycleResponse(ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID, operation string, ref lifecycleReference) (any, error) {
	if ref.AssignmentID.Valid {
		view, err := assigneeView(ctx, q, id, actor, ref.AssignmentID)
		if err == nil || !errors.Is(err, notFound) {
			return view, err
		}
		closed, err := closedAssigneeGrant(ctx, q, id, actor)
		if err != nil {
			return nil, err
		}
		if closed != nil && closed.AssignmentID == ref.AssignmentID {
			return query.ProjectClosed(*closed), nil
		}
		if operation == completeCommand {
			return nil, notFound
		}
		public, err := publicCaseView(ctx, q, id)
		if err == nil && public == nil {
			return nil, notFound
		}
		return public, err
	}
	reporter, err := ownCaseView(ctx, q, id, actor)
	if err != nil || !ref.ReviewID.Valid {
		return reporter, err
	}
	row, err := q.ReadCaseReview(ctx, sqlc.ReadCaseReviewParams{ID: ref.ReviewID, CaseID: id, ReporterID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	return caseReviewReceipt{ID: row.ID, CaseID: row.CaseID, Type: row.Type, State: "queued", CreatedAt: row.CreatedAt.Time.UTC()}, nil
}
