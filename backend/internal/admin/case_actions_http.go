package admin

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func readStaffCaseCommand(c *gin.Context, action string) (staffCaseCommand, error) {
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
	if action == "cancel" && !slices.Contains([]string{"duplicate", "mistake", "withdrawn", "policy_violation", "other"}, cmd.CancelReason) {
		return cmd, errInvalidInput
	}
	if action == "progress" && !slices.Contains([]string{"departed", "arrived", "animal_located", "animal_secured", "specialist_requested", "handover_recorded"}, cmd.Event) {
		return cmd, errInvalidInput
	}
	if action == "complete" {
		cmd.Note = strings.TrimSpace(cmd.Note)
		if !slices.Contains([]string{"assistance_provided", "handed_over", "not_found", "resolved_without_intervention", "deceased", "other"}, cmd.Outcome) ||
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
		if status, code := cases.LifecycleProblem(err); status != 0 {
			err = &staffProblem{status, code, 0}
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
		cmd, err := readStaffCaseCommand(c, action)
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
		var results []json.RawMessage
		err = s.tx(ctx, func(tx pgx.Tx) error {
			actor, err := s.fullStaff(c, tx, true)
			if err != nil {
				return err
			}
			results, err = cmd.execute(ctx, tx, actor, action, id, request)
			return err
		})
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
