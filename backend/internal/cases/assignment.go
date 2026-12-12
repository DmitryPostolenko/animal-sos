package cases

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const claimOperation = "case.claim"
const releaseOperation = "case.release"

type assignmentCommand struct {
	CaseID  pgtype.UUID `json:"case_id"`
	Version int64       `json:"version"`
	Reason  string      `json:"reason"`
}

func (s *service) applyAssignmentCommand(
	ctx context.Context, tx pgx.Tx, actor pgtype.UUID, operation, key string, command assignmentCommand,
) (pgtype.UUID, bool, error) {
	q := sqlc.New(tx)
	var absent pgtype.UUID
	if operation == claimOperation {
		// The account and profile stay stable for the eligibility check.
		_, err := q.LockResponderProfileStatus(ctx, actor)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return absent, false, err
		}
	}
	payload, err := json.Marshal(command)
	if err != nil {
		return absent, false, err
	}
	keyDigest := s.digest("case-assignment-key-v1", []byte(operation+"\x00"+key))
	commandDigest := s.digest("case-assignment-command-v1", payload)
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return absent, false, err
	}
	replay, err := q.FindAssignmentRequest(ctx, sqlc.FindAssignmentRequestParams{
		AccountID: actor, Operation: operation, KeyDigest: keyDigest, At: at,
	})
	if err == nil {
		if replay.CaseID != command.CaseID || !hmac.Equal(replay.CommandDigest, commandDigest) {
			return absent, true, keyReused
		}
		// Serialize the replay projection with release, case edits and region changes.
		_, err := lockAssignmentCase(ctx, q, command.CaseID)
		return replay.AssignmentID, true, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return absent, false, err
	}
	var current sqlc.LockCaseForAssignmentRow
	if operation == claimOperation {
		if err := LockCaseInteractionPair(ctx, q, command.CaseID, actor); errors.Is(err, pgx.ErrNoRows) {
			return absent, false, notFound
		} else if err != nil {
			return absent, false, err
		}
		current, err = lockCaseForClaim(ctx, q, command.CaseID)
	} else {
		current, err = lockAssignmentCase(ctx, q, command.CaseID)
	}
	if err != nil {
		return absent, false, err
	}
	at, err = q.CasePublicationClock(ctx)
	if err != nil {
		return absent, false, err
	}
	var assignment pgtype.UUID
	if operation == claimOperation {
		claim := application.Claim{
			Case:            domain.Case{Status: current.Status, Version: current.Version},
			ExpectedVersion: command.Version, Responder: actor.Bytes,
			Listed:         current.RegionEnabled && current.Visibility == "listed",
			ReportsEnabled: s.cfg.ReportsEnabled,
		}
		id, err := claim.Execute(ctx, postgres.NewAssignments(tx, command.CaseID, at))
		if err != nil {
			return absent, false, assignmentProblem(err)
		}
		assignment = pgtype.UUID{Bytes: id, Valid: true}
	} else {
		assignment, err = performAssigneeRelease(ctx, q, actor, current, command, at)
		if err != nil {
			return absent, false, err
		}
	}
	err = q.RecordAssignmentRequest(ctx, sqlc.RecordAssignmentRequestParams{
		AccountID: actor, Operation: operation, KeyDigest: keyDigest, CommandDigest: commandDigest,
		CaseID: command.CaseID, AssignmentID: assignment,
		ExpiresAt: pgtype.Timestamptz{Time: at.Time.Add(caseRequestKeyTTL), Valid: true},
	})
	return assignment, false, err
}

// LockCaseInteractionPair serializes grant creation with block changes before the case row is locked.
func LockCaseInteractionPair(ctx context.Context, q *sqlc.Queries, caseID, responderID pgtype.UUID) error {
	authorID, err := q.ReadCaseInteractionAuthor(ctx, caseID)
	if err != nil {
		return err
	}
	return q.LockInteractionPair(ctx, sqlc.LockInteractionPairParams{FirstUserID: authorID, SecondUserID: responderID})
}

func lockAssignmentCase(ctx context.Context, q *sqlc.Queries, id pgtype.UUID) (sqlc.LockCaseForAssignmentRow, error) {
	row, err := q.LockCaseForAssignment(ctx, sqlc.LockCaseForAssignmentParams{ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, notFound
	}
	return row, err
}

// Only an open case can be awarded. After a winner commits, other responders can
// check eligibility and the active assignment concurrently under shared locks.
func lockCaseForClaim(ctx context.Context, q *sqlc.Queries, id pgtype.UUID) (sqlc.LockCaseForAssignmentRow, error) {
	row, err := q.LockCaseForAssignment(ctx, sqlc.LockCaseForAssignmentParams{ID: id, OpenOnly: true})
	if !errors.Is(err, pgx.ErrNoRows) {
		return row, err
	}
	nonOpen, err := q.LockNonOpenCaseForClaim(ctx, id)
	if !errors.Is(err, pgx.ErrNoRows) {
		return sqlc.LockCaseForAssignmentRow(nonOpen), err
	}
	// A release or reopen may have made the case writable between the two reads.
	return lockAssignmentCase(ctx, q, id)
}

// StaffAssignment is the staff channel's input after MFA, region checks,
// idempotency replay and the account, profile, pair and case locks.
type StaffAssignment struct {
	CaseID, ActorID, ResponderID pgtype.UUID
	Status                       string
	Version, ExpectedVersion     int64
	Replace                      bool
}

// AppointResponder participates in the staff audit transaction.
func AppointResponder(ctx context.Context, tx pgx.Tx, input StaffAssignment) error {
	at, err := sqlc.New(tx).CasePublicationClock(ctx)
	if err != nil {
		return err
	}
	cmd := application.Appoint{
		Case:            domain.Case{Status: input.Status, Version: input.Version},
		ExpectedVersion: input.ExpectedVersion, Actor: input.ActorID.Bytes,
		Responder: input.ResponderID.Bytes, Replace: input.Replace,
	}
	return assignmentProblem(cmd.Execute(ctx, postgres.NewAssignments(tx, input.CaseID, at)))
}

func performAssigneeRelease(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, current sqlc.LockCaseForAssignmentRow,
	command assignmentCommand, at pgtype.Timestamptz,
) (pgtype.UUID, error) {
	a, err := q.ReadActiveCaseAssignment(ctx, command.CaseID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && a.ResponderID != actor) {
		if !current.RegionEnabled || current.Visibility != "listed" ||
			(current.Status != "open" && current.Status != "accepted" && current.Status != "in_progress") {
			return pgtype.UUID{}, notFound
		}
		return pgtype.UUID{}, ErrAssignmentDenied
	}
	if err != nil {
		return pgtype.UUID{}, err
	}
	if command.Version != current.Version {
		return pgtype.UUID{}, versionConflict
	}
	if (current.Status != "accepted" && current.Status != "in_progress") || current.Version == MaxVersion {
		return pgtype.UUID{}, transitionNotAllowed
	}
	err = releaseAssignment(ctx, q, command.CaseID, a.ID, actor, command.Reason, at)
	return a.ID, err
}

func releaseAssignment(ctx context.Context, q *sqlc.Queries, caseID, assignmentID, actor pgtype.UUID, reason string, at pgtype.Timestamptz) error {
	return releaseAssignmentWithNotices(ctx, q, caseID, assignmentID, actor, reason, at, "case_assignment_released")
}

// The caller holds the case row lock, which serializes changes to the active assignment.
func releaseAssignmentWithNotices(ctx context.Context, q *sqlc.Queries, caseID, assignmentID, actor pgtype.UUID, reason string, at pgtype.Timestamptz, notices ...string) error {
	n, err := q.EndCaseAssignment(ctx, sqlc.EndCaseAssignmentParams{
		ID: assignmentID, EndedAt: at, EndReason: pgtype.Text{String: reason, Valid: true},
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return caseAssignmentChanged
	}
	if err := q.ApplyAssignmentTransition(ctx, sqlc.ApplyAssignmentTransitionParams{ID: caseID, Status: "open", At: at}); err != nil {
		return err
	}
	event, err := q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: caseID, AssignmentID: assignmentID, ActorID: actor, Type: "assignment_released", Visibility: "public", At: at,
	})
	if err != nil {
		return err
	}
	for _, notice := range notices {
		if err := q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: notice, At: at}); err != nil {
			return err
		}
	}
	return q.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
}

func assignmentResponse(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, operation string, caseID, assignmentID pgtype.UUID, replayed bool,
) (any, error) {
	if operation == claimOperation {
		view, err := assigneeView(ctx, q, caseID, actor, assignmentID)
		if err == nil || !replayed || !errors.Is(err, notFound) {
			return view, err
		}
	}
	view, err := publicCaseView(ctx, q, caseID)
	if err != nil {
		return nil, err
	}
	if view == nil {
		if operation == claimOperation {
			return nil, notFound
		}
		return nil, nil
	}
	return view, nil
}
