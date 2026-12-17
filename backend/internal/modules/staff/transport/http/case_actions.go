package transport

import (
	"errors"
	"strings"
	"unicode/utf8"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func (s caseworkHandler) readStaffCaseCommand(c *gin.Context, action string) (application.StaffCaseCommand, error) {
	var cmd staffCaseCommand
	fields := []string{"reason"}
	var optional []string
	switch action {
	case "assign":
		fields = append(fields, "responder_id")
		optional = []string{"replace_active_assignment"}
	case "progress":
		fields = append(fields, "event")
	case "complete":
		fields = append(fields, "outcome", "outcome_note")
	case "cancel":
		fields = append(fields, "cancel_reason")
	case "compare":
		fields = append(fields, "target_case_id")
	case "merge":
		fields = append(fields, "target_case_id", "target_version")
	}
	if !readDirectoryObject(c, 8192, fields, optional, nil, &cmd) {
		return application.StaffCaseCommand(cmd), application.ErrInvalidInput
	}
	var ok bool
	cmd.Reason, ok = application.CleanDirectoryText(cmd.Reason, 500)
	if !ok {
		return application.StaffCaseCommand(cmd), application.ErrInvalidInput
	}
	if action == "assign" {
		id := application.ParseID(cmd.ResponderID)
		if !id.Valid {
			return application.StaffCaseCommand(cmd), application.ErrInvalidInput
		}
		cmd.ResponderID = id.String()
	}
	if action == "compare" || action == "merge" {
		id := application.ParseID(cmd.TargetID)
		if !id.Valid || id == application.ParseID(c.Param("id")) {
			return application.StaffCaseCommand(cmd), application.ErrInvalidInput
		}
		cmd.TargetID = id.String()
	}
	if action == "merge" && (cmd.TargetVersion < 1 || cmd.TargetVersion > application.MaxStaffCaseVersion) {
		return application.StaffCaseCommand(cmd), application.ErrInvalidInput
	}
	if action == "cancel" && !s.caseRules.ValidStaffCancellation(cmd.CancelReason) {
		return application.StaffCaseCommand(cmd), application.ErrInvalidInput
	}
	if action == "progress" && !s.caseRules.ValidMilestone(cmd.Event) {
		return application.StaffCaseCommand(cmd), application.ErrInvalidInput
	}
	if action == "complete" {
		cmd.Note = strings.TrimSpace(cmd.Note)
		if !s.caseRules.ValidOutcome(cmd.Outcome) ||
			cmd.Note == "" || strings.ContainsRune(cmd.Note, 0) || utf8.RuneCountInString(cmd.Note) > 1000 {
			return application.StaffCaseCommand(cmd), application.ErrInvalidInput
		}
	}
	if action != "compare" {
		var err error
		cmd.Version, err = cases.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
		return application.StaffCaseCommand(cmd), err
	}
	return application.StaffCaseCommand(cmd), nil
}

func writeStaffCaseError(c *gin.Context, err error) {
	var problem *application.Failure
	if !errors.As(err, &problem) {
		var failure *cases.Failure
		if errors.As(err, &failure) {
			status := 409
			switch failure {
			case cases.ErrInvalid:
				status = 400
			case cases.ErrReadOnly, cases.ErrAssignmentDenied:
				status = 403
			case cases.ErrNotFound:
				status = 404
			case cases.ErrVersionRequired:
				status = 428
			case cases.ErrUnavailable:
				status = 503
			}
			httpapi.Problem(c, status, failure.Code, failure.RetryAfter)
			return
		}
	}
	writeStaffError(c, err)
}

func (s caseworkHandler) staffCaseAction(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := application.ParseID(c.Param("id"))
		if !id.Valid || c.Request.URL.RawQuery != "" {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		cmd, err := s.readStaffCaseCommand(c, action)
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		var request application.Request
		if action != "compare" {
			// Include both expected versions in the fingerprint, including the header version.
			request, err = s.newDirectoryRequest(c, "case_"+action, id, struct {
				Version int64
				Body    staffCaseCommand
			}{cmd.Version, staffCaseCommand(cmd)})
			if err != nil {
				writeStaffError(c, err)
				return
			}
		}
		ctx := c.Request.Context()
		results, err := s.ops.ApplyCaseAction(ctx, s.credentials(c), cmd, action, id, request)
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		if len(results) == 2 {
			c.JSON(200, struct {
				Source cases.StaffCaseDetail `json:"source"`
				Target cases.StaffCaseDetail `json:"target"`
			}{Source: results[0], Target: results[1]})
			return
		}
		c.JSON(200, results[0])
	}
}
