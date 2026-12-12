package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Lifecycle binds the actor and current grant to the locked case. A reporter
// request can legitimately have no assignment, so retain the nullable ID.
type Lifecycle struct {
	store             Assignments
	actor, assignment pgtype.UUID
}

func NewLifecycle(tx pgx.Tx, id, actor, assignment pgtype.UUID, at pgtype.Timestamptz) Lifecycle {
	return Lifecycle{store: NewAssignments(tx, id, at), actor: actor, assignment: assignment}
}

func (s Lifecycle) Recorded(ctx context.Context, event string) (bool, error) {
	return s.store.q.ReadCaseMilestone(ctx, sqlc.ReadCaseMilestoneParams{AssignmentID: s.assignment, Type: event})
}

func (s Lifecycle) Append(ctx context.Context, change domain.Milestone) error {
	return s.advance(ctx, change.Status, change.Event, change.Visibility, "case_progress")
}

func (s Lifecycle) TouchMergeTarget(ctx context.Context, status string) error {
	return s.advance(ctx, status, "case_updated", "participant", "case_updated")
}

func (s Lifecycle) advance(ctx context.Context, status, eventType, visibility, kind string) error {
	if err := s.store.q.ApplyLifecycleProgress(ctx, sqlc.ApplyLifecycleProgressParams{CaseID: s.store.caseID, Status: status, At: s.store.at}); err != nil {
		return err
	}
	event, err := s.store.q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: s.store.caseID, ActorID: s.actor, AssignmentID: s.assignment,
		Type: eventType, Visibility: visibility, At: s.store.at,
	})
	if err != nil {
		return err
	}
	return s.store.q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: kind, At: s.store.at})
}

func (s Lifecycle) Close(ctx context.Context, command domain.Closure, duplicate value.ID) error {
	status := command.Status
	if s.assignment.Valid {
		if err := s.store.end(ctx, s.assignment, command.EndReason); err != nil {
			return err
		}
	}
	eventInput := sqlc.InsertLifecycleEventParams{
		CaseID: s.store.caseID, ActorID: s.actor, Type: status,
		AssignmentID: s.assignment, Visibility: "public", PrivateNote: lifecycleText(command.Note), At: s.store.at,
	}
	change := sqlc.ApplyLifecycleClosureParams{
		CaseID: s.store.caseID, AssignmentID: s.assignment, DuplicateOfID: pgtype.UUID(duplicate),
		Status: status, At: s.store.at, Outcome: lifecycleText(command.Outcome),
		CancelReason: lifecycleText(command.CancelReason),
	}
	if command.Status == "completed" {
		change.OutcomeNote = lifecycleText(command.Note)
		eventInput.Outcome = change.Outcome
	}
	event, err := s.store.q.InsertLifecycleEvent(ctx, eventInput)
	if err != nil {
		return err
	}
	change.EventID = event
	if err := s.store.q.ApplyLifecycleClosure(ctx, change); err != nil {
		return err
	}
	if err := s.store.q.ResolveQueuedCaseReviews(ctx, s.store.caseID); err != nil {
		return err
	}
	return s.store.q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: "case_" + status, At: s.store.at})
}

func (s Lifecycle) Reopen(ctx context.Context) error {
	id, actor, at := s.store.caseID, s.actor, s.store.at
	if err := s.store.q.ApplyLifecycleReopen(ctx, sqlc.ApplyLifecycleReopenParams{CaseID: id, At: at}); err != nil {
		return err
	}
	if err := s.store.q.ResolveQueuedCaseReviews(ctx, id); err != nil {
		return err
	}
	event, err := s.store.q.InsertAssignmentEvent(ctx, sqlc.InsertAssignmentEventParams{CaseID: id, ActorID: actor, Type: "reopened", At: at})
	if err != nil {
		return err
	}
	return s.store.q.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
}

func (s Lifecycle) QueueReview(ctx context.Context, version int64, kind, reason, note string) (value.ID, error) {
	found, err := s.store.q.FindCaseReview(ctx, sqlc.FindCaseReviewParams{
		CaseID: s.store.caseID, ReporterID: s.actor, CaseVersion: version, Type: kind,
	})
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return value.ID(found), err
	}
	id, err := s.store.q.CreateCaseReview(ctx, sqlc.CreateCaseReviewParams{
		CaseID: s.store.caseID, ReporterID: s.actor, CaseVersion: version, Type: kind,
		Reason: reason, Note: lifecycleText(note), CreatedAt: s.store.at,
	})
	if err != nil {
		return value.ID(id), err
	}
	event, err := s.store.q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: s.store.caseID, ActorID: s.actor, Type: kind, Visibility: "staff", At: s.store.at,
	})
	if err != nil {
		return value.ID(id), err
	}
	return value.ID(id), s.store.q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: "case_" + kind, At: s.store.at})
}

func lifecycleText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}
