package transport

import (
	"net/http"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

func parseLifecycleCommand(raw []byte, operation string) (command.LifecycleInput, bool) {
	var cmd command.LifecycleInput
	var note *string
	switch operation {
	case command.Progress:
		valid := decodeCreateObject(raw, map[string]createField{"event": {target: &cmd.Event}})
		return cmd, valid && command.ValidMilestone(cmd.Event)
	case command.Complete:
		if !decodeCreateObject(raw, map[string]createField{
			"outcome":      {target: &cmd.Outcome},
			"outcome_note": {target: &note},
		}) || !command.ValidOutcome(cmd.Outcome) {
			return cmd, false
		}
	case command.Cancel:
		if !decodeCreateObject(raw, map[string]createField{
			"cancel_reason": {target: &cmd.Reason},
			"note":          {target: &note, optional: true},
		}) || !command.ReporterCancellation(cmd.Reason) || (cmd.Reason == "other" && note == nil) {
			return cmd, false
		}
	case command.ReopenRequest:
		if !decodeCreateObject(raw, map[string]createField{
			"reason": {target: &cmd.Reason}, "note": {target: &note},
		}) || (cmd.Reason != "help_still_needed" && cmd.Reason != "outcome_incorrect") {
			return cmd, false
		}
	}
	if note != nil {
		cmd.Note = strings.TrimSpace(*note)
		if !validPrivateText(note, 1000) || cmd.Note == "" {
			return cmd, false
		}
	}
	return cmd, true
}

func (s Coordination) registerLifecycle(api *gin.RouterGroup) {
	api.POST("/cases/:id/progress", s.handleLifecycle(command.Progress))
	api.POST("/cases/:id/complete", s.handleLifecycle(command.Complete))
	api.POST("/cases/:id/cancel", s.handleLifecycle(command.Cancel))
	api.POST("/cases/:id/reopen-request", s.handleLifecycle(command.ReopenRequest))
}

func (s Coordination) handleLifecycle(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		raw, key, ok := readCaseCommand(c)
		id := value.ParseID(c.Param("id"))
		if !ok || !id.Valid || c.Request.URL.RawQuery != "" {
			writeCaseProblem(c, contract.ErrInvalid)
			return
		}
		cmd, valid := parseLifecycleCommand(raw, operation)
		if !valid {
			writeCaseProblem(c, contract.ErrInvalid)
			return
		}
		cmd.CaseID = id
		view, err := s.Lifecycle(c.Request.Context(), credentials(c), expected(c), operation, key, cmd)
		if err != nil {
			writeCaseProblem(c, err)
			return
		}
		if receipt, isReceipt := view.(model.ReviewReceipt); isReceipt {
			c.JSON(http.StatusAccepted, reviewReceiptResponse(receipt))
			return
		}
		if detail, ok := view.(model.Detail); ok {
			respond(c, presentDetail(detail), nil)
			return
		}
		writeCaseProblem(c, contract.ErrUnavailable)
	}
}
