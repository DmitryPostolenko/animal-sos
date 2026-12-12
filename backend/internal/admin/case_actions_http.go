package admin

import (
	"errors"
	"strings"
	"unicode/utf8"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/gin-gonic/gin"
)

func (s *Service) readStaffCaseCommand(c *gin.Context, action string) (staffCaseCommand, error) {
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
		return cmd, errInvalidInput
	}
	var ok bool
	cmd.Reason, ok = cleanDirectoryText(cmd.Reason, 500)
	if !ok {
		return cmd, errInvalidInput
	}
	if action == "assign" {
		id := readUUID(cmd.ResponderID)
		if !id.Valid {
			return cmd, errInvalidInput
		}
		cmd.ResponderID = id.String()
	}
	if action == "compare" || action == "merge" {
		id := readUUID(cmd.TargetID)
		if !id.Valid || id == readUUID(c.Param("id")) {
			return cmd, errInvalidInput
		}
		cmd.TargetID = id.String()
	}
	if action == "merge" && (cmd.TargetVersion < 1 || cmd.TargetVersion > maxStaffCaseVersion) {
		return cmd, errInvalidInput
	}
	if action == "cancel" && !s.caseRules.ValidStaffCancellation(cmd.CancelReason) {
		return cmd, errInvalidInput
	}
	if action == "progress" && !s.caseRules.ValidMilestone(cmd.Event) {
		return cmd, errInvalidInput
	}
	if action == "complete" {
		cmd.Note = strings.TrimSpace(cmd.Note)
		if !s.caseRules.ValidOutcome(cmd.Outcome) ||
			cmd.Note == "" || strings.ContainsRune(cmd.Note, 0) || utf8.RuneCountInString(cmd.Note) > 1000 {
			return cmd, errInvalidInput
		}
	}
	if action != "compare" {
		var err error
		cmd.Version, err = cases.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
		return cmd, err
	}
	return cmd, nil
}

func writeStaffCaseError(c *gin.Context, err error) {
	var problem *staffProblem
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
			err = &staffProblem{status, failure.Code, failure.RetryAfter}
		}
	}
	writeStaffError(c, err)
}

func (s *Service) staffCaseAction(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := readUUID(c.Param("id"))
		if !id.Valid || c.Request.URL.RawQuery != "" {
			writeStaffError(c, errInvalidInput)
			return
		}
		cmd, err := s.readStaffCaseCommand(c, action)
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		var request directoryRequest
		if action != "compare" {
			// Include both expected versions in the fingerprint, including the header version.
			request, err = s.newDirectoryRequest(c, "case_"+action, id, struct {
				Version int64
				Body    staffCaseCommand
			}{cmd.Version, cmd})
			if err != nil {
				writeStaffError(c, err)
				return
			}
		}
		ctx := c.Request.Context()
		results, err := s.applyCaseAction(ctx, s.credentials(c), cmd, action, id, request)
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		if len(results) == 2 {
			c.JSON(200, gin.H{"source": results[0], "target": results[1]})
			return
		}
		c.JSON(200, results[0])
	}
}
