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

func (s *service) registerLifecycle(api *gin.RouterGroup) {
	api.POST("/cases/:id/progress", s.handleLifecycle(progressCommand))
	api.POST("/cases/:id/complete", s.handleLifecycle(completeCommand))
	api.POST("/cases/:id/cancel", s.handleLifecycle(cancelCommand))
	api.POST("/cases/:id/reopen-request", s.handleLifecycle(reopenRequestCommand))
}

func (s *service) handleLifecycle(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		raw, key, ok := readCaseCommand(c)
		id := caseUUID(c.Param("id"))
		if !ok || !id.Valid || c.Request.URL.RawQuery != "" {
			writeCaseProblem(c, invalidInput)
			return
		}
		command, valid := parseLifecycleCommand(raw, operation)
		if !valid {
			writeCaseProblem(c, invalidInput)
			return
		}
		command.CaseID = id
		view, err := s.changeLifecycle(c.Request, operation, key, command)
		if err != nil {
			writeCaseProblem(c, err)
			return
		}
		if _, isReceipt := view.(caseReviewReceipt); isReceipt {
			c.JSON(http.StatusAccepted, view)
			return
		}
		c.JSON(http.StatusOK, view)
	}
}

func parseLifecycleCommand(raw []byte, operation string) (lifecycleCommand, bool) {
	var command lifecycleCommand
	var note *string
	switch operation {
	case progressCommand:
		valid := decodeCreateObject(raw, map[string]createField{"event": {target: &command.Event}})
		return command, valid && validMilestone(command.Event)
	case completeCommand:
		if !decodeCreateObject(raw, map[string]createField{
			"outcome":      {target: &command.Outcome},
			"outcome_note": {target: &note},
		}) || !validCaseOutcome(command.Outcome) {
			return command, false
		}
	case cancelCommand:
		if !decodeCreateObject(raw, map[string]createField{
			"cancel_reason": {target: &command.Reason},
			"note":          {target: &note, optional: true},
		}) || !validReporterCancelReason(command.Reason) || (command.Reason == "other" && note == nil) {
			return command, false
		}
	case reopenRequestCommand:
		if !decodeCreateObject(raw, map[string]createField{
			"reason": {target: &command.Reason}, "note": {target: &note},
		}) || (command.Reason != "help_still_needed" && command.Reason != "outcome_incorrect") {
			return command, false
		}
	}
	if note != nil {
		command.Note = strings.TrimSpace(*note)
		if !validPrivateText(note, 1000) || command.Note == "" {
			return command, false
		}
	}
	return command, true
}

func (s *service) changeLifecycle(request *http.Request, operation, key string, command lifecycleCommand) (any, error) {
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
	current, err := lockAssignmentCase(ctx, q, command.CaseID)
	if err != nil {
		return nil, err
	}
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return nil, err
	}
	ref, err := s.recordLifecycleCommand(ctx, q, current, actor, operation, key, command, at)
	if err != nil {
		return nil, err
	}
	view, err := lifecycleResponse(ctx, q, command.CaseID, actor, operation, ref)
	if err != nil {
		return nil, err
	}
	return view, tx.Commit(ctx)
}

func (s *service) recordLifecycleCommand(
	ctx context.Context, q *sqlc.Queries, current sqlc.LockCaseForAssignmentRow, actor pgtype.UUID,
	operation, key string, command lifecycleCommand, at pgtype.Timestamptz,
) (lifecycleReference, error) {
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
	ref, err = applyMobileLifecycle(ctx, q, current, actor, operation, command, at)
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
	ctx context.Context, q *sqlc.Queries, current sqlc.LockCaseForAssignmentRow, actor pgtype.UUID,
	operation string, command lifecycleCommand, at pgtype.Timestamptz,
) (lifecycleReference, error) {
	var ref lifecycleReference
	grant, err := currentCaseGrant(ctx, q, command.CaseID, actor)
	if err != nil {
		return ref, err
	}
	assigned := current.Status == "accepted" || current.Status == "in_progress"
	terminal := current.Status == "completed" || current.Status == "cancelled"
	assigneeAction := operation == progressCommand || (operation == completeCommand && assigned)
	if assigneeAction {
		if !assigned || !grant.AssignmentID.Valid {
			return ref, assignmentDenied
		}
		ref.AssignmentID = grant.AssignmentID
	} else if !grant.Reporter {
		return ref, assignmentDenied
	}
	if operation == progressCommand {
		recorded, err := q.ReadCaseMilestone(ctx, sqlc.ReadCaseMilestoneParams{AssignmentID: ref.AssignmentID, Type: command.Event})
		if err != nil || recorded {
			return ref, err
		}
	}
	if current.Version != command.Version {
		return ref, versionConflict
	}
	if current.Version == maximumCaseVersion {
		return ref, transitionNotAllowed
	}
	closure := LifecycleClosure{
		CaseID: command.CaseID, AssignmentID: ref.AssignmentID, ActorID: actor,
		Outcome: command.Outcome, Note: command.Note, At: at,
	}
	switch operation {
	case progressCommand:
		return ref, RecordLifecycleProgress(ctx, q, LifecycleProgress{
			CaseID: command.CaseID, AssignmentID: ref.AssignmentID, ActorID: actor,
			Event: command.Event, Status: current.Status, At: at,
		})
	case completeCommand:
		if terminal {
			return ref, transitionNotAllowed
		}
		return ref, CloseCaseLifecycle(ctx, q, closure)
	case cancelCommand:
		if terminal {
			return ref, transitionNotAllowed
		}
		if !assigned {
			closure.CancelReason = command.Reason
			return ref, CloseCaseLifecycle(ctx, q, closure)
		}
		ref.ReviewID, err = queueLifecycleReview(ctx, q, actor, command, "cancel_requested", at)
	case reopenRequestCommand:
		if !terminal {
			return ref, transitionNotAllowed
		}
		ref.ReviewID, err = queueLifecycleReview(ctx, q, actor, command, "reopen_requested", at)
	}
	return ref, err
}

func queueLifecycleReview(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, command lifecycleCommand, kind string, at pgtype.Timestamptz,
) (pgtype.UUID, error) {
	found, err := q.FindCaseReview(ctx, sqlc.FindCaseReviewParams{
		CaseID: command.CaseID, ReporterID: actor, CaseVersion: command.Version, Type: kind,
	})
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return found, err
	}
	id, err := q.CreateCaseReview(ctx, sqlc.CreateCaseReviewParams{
		CaseID: command.CaseID, ReporterID: actor, CaseVersion: command.Version, Type: kind,
		Reason: command.Reason, Note: lifecycleText(command.Note), CreatedAt: at,
	})
	if err != nil {
		return id, err
	}
	event, err := q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: command.CaseID, ActorID: actor, Type: kind, Visibility: "staff", At: at,
	})
	if err != nil {
		return id, err
	}
	return id, q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: "case_" + kind, At: at})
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
			return projectClosedCase(id, *closed), nil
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
