package cases

import (
	"context"
	"errors"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

type LifecycleProgress struct {
	CaseID, AssignmentID, ActorID pgtype.UUID
	Event, Status                 string
	At                            pgtype.Timestamptz
}

type LifecycleClosure struct {
	CaseID, AssignmentID, ActorID, DuplicateOfID pgtype.UUID
	Outcome, Note, CancelReason, EndReason       string
	At                                           pgtype.Timestamptz
}

// ExpectedCaseVersion validates the version header shared by mobile and staff case actions.
func ExpectedCaseVersion(values []string) (int64, error) { return casePatchVersion(values) }

// LifecycleProblem exposes the public conflict or validation code to staff routes.
func LifecycleProblem(err error) (int, string) {
	var problem *caseProblem
	if errors.As(err, &problem) {
		return problem.status, problem.code
	}
	return 0, ""
}

func validMilestone(event string) bool {
	return slices.Contains([]string{"departed", "arrived", "animal_located", "animal_secured", "specialist_requested", "handover_recorded"}, event)
}

func validCaseOutcome(outcome string) bool {
	return slices.Contains([]string{"assistance_provided", "handed_over", "not_found", "resolved_without_intervention", "deceased", "other"}, outcome)
}

func validReporterCancelReason(reason string) bool {
	return slices.Contains([]string{"duplicate", "mistake", "withdrawn", "other"}, reason)
}

// RecordLifecycleProgress appends a milestone while the caller holds the case lock.
func RecordLifecycleProgress(ctx context.Context, q *sqlc.Queries, command LifecycleProgress) error {
	if !command.AssignmentID.Valid || (command.Status != "accepted" && command.Status != "in_progress") {
		return transitionNotAllowed
	}
	if !validMilestone(command.Event) {
		return invalidInput
	}
	recorded, err := q.ReadCaseMilestone(ctx, sqlc.ReadCaseMilestoneParams{AssignmentID: command.AssignmentID, Type: command.Event})
	if err != nil || recorded {
		return err
	}
	status, visibility := command.Status, "participant"
	if command.Event == "departed" || command.Event == "arrived" {
		status, visibility = "in_progress", "public"
	}
	if err := q.ApplyLifecycleProgress(ctx, sqlc.ApplyLifecycleProgressParams{CaseID: command.CaseID, Status: status, At: command.At}); err != nil {
		return err
	}
	event, err := q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: command.CaseID, ActorID: command.ActorID, Type: command.Event,
		AssignmentID: command.AssignmentID, Visibility: visibility, At: command.At,
	})
	if err != nil {
		return err
	}
	return q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: "case_progress", At: command.At})
}

// CloseCaseLifecycle ends the active assignment and records the terminal event under the case lock.
func CloseCaseLifecycle(ctx context.Context, q *sqlc.Queries, command LifecycleClosure) error {
	completes := command.Outcome != ""
	if completes {
		if !validCaseOutcome(command.Outcome) || command.CancelReason != "" || command.Note == "" {
			return invalidInput
		}
	} else if !validReporterCancelReason(command.CancelReason) && command.CancelReason != "policy_violation" {
		return invalidInput
	}
	status := "cancelled"
	if completes {
		status = "completed"
	}
	if command.AssignmentID.Valid {
		reason := command.EndReason
		if reason == "" {
			reason = status
		}
		count, err := q.EndCaseAssignment(ctx, sqlc.EndCaseAssignmentParams{
			ID: command.AssignmentID, EndedAt: command.At, EndReason: lifecycleText(reason),
		})
		if err != nil {
			return err
		}
		if count != 1 {
			return caseAssignmentChanged
		}
	}
	eventInput := sqlc.InsertLifecycleEventParams{
		CaseID: command.CaseID, ActorID: command.ActorID, Type: status,
		AssignmentID: command.AssignmentID, Visibility: "public", PrivateNote: lifecycleText(command.Note), At: command.At,
	}
	change := sqlc.ApplyLifecycleClosureParams{
		CaseID: command.CaseID, AssignmentID: command.AssignmentID, DuplicateOfID: command.DuplicateOfID,
		Status: status, At: command.At, Outcome: lifecycleText(command.Outcome),
		CancelReason: lifecycleText(command.CancelReason),
	}
	if completes {
		change.OutcomeNote = lifecycleText(command.Note)
		eventInput.Outcome = change.Outcome
	}
	event, err := q.InsertLifecycleEvent(ctx, eventInput)
	if err != nil {
		return err
	}
	change.EventID = event
	if err := q.ApplyLifecycleClosure(ctx, change); err != nil {
		return err
	}
	if err := q.ResolveQueuedCaseReviews(ctx, command.CaseID); err != nil {
		return err
	}
	return q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: "case_" + status, At: command.At})
}

// ReopenCaseLifecycle clears terminal grants and starts a new dispatch generation.
func ReopenCaseLifecycle(ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID, at pgtype.Timestamptz) error {
	if err := q.ApplyLifecycleReopen(ctx, sqlc.ApplyLifecycleReopenParams{CaseID: id, At: at}); err != nil {
		return err
	}
	if err := q.ResolveQueuedCaseReviews(ctx, id); err != nil {
		return err
	}
	event, err := q.InsertAssignmentEvent(ctx, sqlc.InsertAssignmentEventParams{CaseID: id, ActorID: actor, Type: "reopened", At: at})
	if err != nil {
		return err
	}
	return q.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
}

// ReleaseCaseLifecycle is the staff entry point for the common release transaction.
func ReleaseCaseLifecycle(ctx context.Context, q *sqlc.Queries, id, assignment, actor pgtype.UUID, reason string, at pgtype.Timestamptz) error {
	return releaseAssignment(ctx, q, id, assignment, actor, reason, at)
}

// ReleaseCaseForBlock reopens a case and queues an operator notice while the caller holds the case lock.
func ReleaseCaseForBlock(ctx context.Context, q *sqlc.Queries, id, assignment, actor pgtype.UUID, at pgtype.Timestamptz) error {
	if err := releaseAssignmentWithNotices(ctx, q, id, assignment, actor, "participant_block", at, "operator_case_blocked"); err != nil {
		return err
	}
	return q.QueueAssignmentHandoff(ctx, id)
}

func lifecycleText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}
