package cases

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
)

func (s *Handler) registerLifecycle(api *gin.RouterGroup) {
	api.POST("/cases/:id/progress", s.handleLifecycle(progressCommand))
	api.POST("/cases/:id/complete", s.handleLifecycle(completeCommand))
	api.POST("/cases/:id/cancel", s.handleLifecycle(cancelCommand))
	api.POST("/cases/:id/reopen-request", s.handleLifecycle(reopenRequestCommand))
}

func (s *Handler) handleLifecycle(operation string) gin.HandlerFunc {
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
		return command, valid && ValidMilestone(command.Event)
	case completeCommand:
		if !decodeCreateObject(raw, map[string]createField{
			"outcome":      {target: &command.Outcome},
			"outcome_note": {target: &note},
		}) || !ValidOutcome(command.Outcome) {
			return command, false
		}
	case cancelCommand:
		if !decodeCreateObject(raw, map[string]createField{
			"cancel_reason": {target: &command.Reason},
			"note":          {target: &note, optional: true},
		}) || !domain.ReporterCancellation(command.Reason) || (command.Reason == "other" && note == nil) {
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

func (s *Handler) changeLifecycle(request *http.Request, operation, key string, command lifecycleCommand) (any, error) {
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
	ref, err := s.recordLifecycleCommand(ctx, tx, current, actor, operation, key, command, at)
	if err != nil {
		return nil, err
	}
	view, err := lifecycleResponse(ctx, q, command.CaseID, actor, operation, ref)
	if err != nil {
		return nil, err
	}
	return view, tx.Commit(ctx)
}
