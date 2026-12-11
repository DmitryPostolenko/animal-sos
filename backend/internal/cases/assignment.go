package cases

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const claimOperation = "case.claim"
const releaseOperation = "case.release"

var (
	assignmentDenied = &caseProblem{status: http.StatusForbidden, code: "ACCESS_DENIED"}
	alreadyAssigned  = &caseProblem{status: http.StatusConflict, code: "CASE_ALREADY_ASSIGNED"}
)

type assignmentCommand struct {
	CaseID  pgtype.UUID `json:"case_id"`
	Version int64       `json:"version"`
	Reason  string      `json:"reason"`
}

func (s *service) claimCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	key, ok := readCaseKey(c)
	if !ok || !emptyCaseCommand(c.Request) {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.respondToAssignment(c, claimOperation, key, "")
}

func (s *service) releaseCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	raw, key, ok := readCaseCommand(c)
	var reason *string
	if !ok || c.Request.URL.RawQuery != "" || !decodeCreateObject(raw, map[string]createField{"reason": {target: &reason}}) ||
		!validPrivateText(reason, 1000) || strings.TrimSpace(*reason) == "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.respondToAssignment(c, releaseOperation, key, strings.TrimSpace(*reason))
}

func (s *service) respondToAssignment(c *gin.Context, operation, key, reason string) {
	id := caseUUID(c.Param("id"))
	if !id.Valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	view, err := s.changeAssignment(c.Request, operation, key, assignmentCommand{CaseID: id, Reason: reason})
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	if view == nil {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (s *service) changeAssignment(request *http.Request, operation, key string, command assignmentCommand) (any, error) {
	ctx, cancel := context.WithTimeout(request.Context(), 4*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '1500ms'"); err != nil {
		return nil, err
	}
	q := sqlc.New(tx)
	actor, err := s.auth.ActiveAccountInTx(request.WithContext(ctx), q)
	if err != nil {
		return nil, err
	}
	command.Version, err = casePatchVersion(request.Header.Values("If-Match"))
	if err != nil {
		return nil, err
	}
	if operation == claimOperation {
		// The account and profile stay stable for the eligibility check.
		_, err := q.LockResponderProfileStatus(ctx, actor)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	assignment, replayed, err := s.applyAssignmentCommand(ctx, q, actor, operation, key, command)
	if err != nil {
		return nil, err
	}
	view, err := assignmentResponse(ctx, q, actor, operation, command.CaseID, assignment, replayed)
	if err != nil {
		return nil, err
	}
	return view, tx.Commit(ctx)
}

func (s *service) applyAssignmentCommand(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, operation, key string, command assignmentCommand,
) (pgtype.UUID, bool, error) {
	var absent pgtype.UUID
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
		assignment, err = s.claimAssignment(ctx, q, actor, current, command, at)
	} else {
		assignment, err = performAssigneeRelease(ctx, q, actor, current, command, at)
	}
	if err != nil {
		return absent, false, err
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

func (s *service) claimAssignment(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, current sqlc.LockCaseForAssignmentRow,
	command assignmentCommand, at pgtype.Timestamptz,
) (pgtype.UUID, error) {
	var absent pgtype.UUID
	if !current.RegionEnabled || current.Visibility != "listed" {
		return absent, notFound
	}
	if current.Status != "open" && current.Status != "accepted" && current.Status != "in_progress" {
		return absent, notFound
	}
	allowed, err := q.MayClaimCase(ctx, sqlc.MayClaimCaseParams{CaseID: command.CaseID, ResponderID: actor})
	if err != nil {
		return absent, err
	}
	if !allowed {
		return absent, assignmentDenied
	}
	_, err = q.ReadActiveCaseAssignment(ctx, command.CaseID)
	if err == nil {
		return absent, alreadyAssigned
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return absent, err
	}
	if command.Version != current.Version {
		return absent, versionConflict
	}
	if current.Status != "open" || current.Version == maximumCaseVersion {
		return absent, transitionNotAllowed
	}
	if !s.cfg.ReportsEnabled {
		return absent, readOnly
	}
	id, err := q.InsertCaseAssignment(ctx, sqlc.InsertCaseAssignmentParams{
		CaseID: command.CaseID, ResponderID: actor, StartedAt: at,
	})
	if err != nil {
		var conflict *pgconn.PgError
		if errors.As(err, &conflict) && conflict.ConstraintName == "case_assignments_one_active" {
			return absent, alreadyAssigned
		}
		return absent, err
	}
	err = recordAssignmentTransition(ctx, q, command.CaseID, id, actor, "accepted", "assigned", at, "case_assigned")
	return id, err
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
		return pgtype.UUID{}, assignmentDenied
	}
	if err != nil {
		return pgtype.UUID{}, err
	}
	if command.Version != current.Version {
		return pgtype.UUID{}, versionConflict
	}
	if (current.Status != "accepted" && current.Status != "in_progress") || current.Version == maximumCaseVersion {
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
	return recordAssignmentTransition(ctx, q, caseID, assignmentID, actor, "open", "assignment_released", at, notices...)
}

func recordAssignmentTransition(
	ctx context.Context, q *sqlc.Queries, id, assignmentID, actor pgtype.UUID, status, eventType string, at pgtype.Timestamptz, notices ...string,
) error {
	if err := q.ApplyAssignmentTransition(ctx, sqlc.ApplyAssignmentTransitionParams{ID: id, Status: status, At: at}); err != nil {
		return err
	}
	event, err := q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: id, AssignmentID: assignmentID, ActorID: actor, Type: eventType, Visibility: "public", At: at,
	})
	if err != nil {
		return err
	}
	for _, notice := range notices {
		if err := q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: notice, At: at}); err != nil {
			return err
		}
	}
	if status == "open" {
		return q.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
	}
	return nil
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
