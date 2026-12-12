package cases

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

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

func ValidMilestone(event string) bool {
	_, err := domain.Progress("", event)
	return err == nil
}

func ValidOutcome(outcome string) bool { return domain.ValidOutcome(outcome) }

func ValidStaffCancellation(reason string) bool {
	_, err := domain.Cancel(reason, "", true)
	return err == nil
}

type LockedCase struct {
	ID                       pgtype.UUID
	Status                   string
	Version, ExpectedVersion int64
}

type StaffLifecycle struct {
	Source, Target                                     LockedCase
	Actor                                              pgtype.UUID
	Action, Event, Outcome, Note, CancelReason, Reason string
}

// ApplyStaffLifecycle runs after staff authorization, replay checks and
// ordered row locks. The caller records the audit and receipt before commit.
func ApplyStaffLifecycle(ctx context.Context, tx pgx.Tx, cmd StaffLifecycle) error {
	q := sqlc.New(tx)
	source, target := cmd.Source, cmd.Target
	active, err := q.ReadActiveCaseAssignment(ctx, source.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	state := domain.Case{Status: source.Status, Version: source.Version}
	other := domain.Case{Status: target.Status, Version: target.Version}
	if err := state.CheckStaffAction(cmd.Action, active.ID.Valid, source.ExpectedVersion, other, target.ExpectedVersion); err != nil {
		return caseDomainProblem(err)
	}
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return err
	}
	store := postgres.NewLifecycle(tx, source.ID, cmd.Actor, active.ID, at)
	var closure domain.Closure
	var duplicate pgtype.UUID
	switch cmd.Action {
	case "release":
		return releaseLocked(ctx, tx, source.ID, active.ID, cmd.Actor, domain.RequestedRelease(cmd.Reason), at)
	case "progress":
		return caseDomainProblem(application.RecordProgress(ctx, store, state, source.ExpectedVersion, cmd.Event))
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
		return transitionNotAllowed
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
	return postgres.NewLifecycle(tx, target.ID, cmd.Actor, pgtype.UUID{}, at).TouchMergeTarget(ctx, target.Status)
}
func lifecycleText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func caseDomainProblem(err error) error {
	switch err {
	case domain.ErrGrantChanged:
		return caseAssignmentChanged
	case domain.ErrInvalid:
		return invalidInput
	case domain.ErrHidden:
		return notFound
	case domain.ErrIneligible:
		return ErrAssignmentDenied
	case domain.ErrAssigned:
		return alreadyAssigned
	case domain.ErrVersion:
		return versionConflict
	case domain.ErrTransition:
		return transitionNotAllowed
	case domain.ErrReadOnly:
		return readOnly
	default:
		return err
	}
}
