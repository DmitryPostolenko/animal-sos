package transport

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s grantsHandler) handleRoleChange(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		command, ok := readStaffRoleCommand(c, action)
		keys := c.Request.Header.Values("Idempotency-Key")
		if !ok || len(keys) != 1 || !application.StaffRoleKeyPattern.MatchString(keys[0]) {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		body, err := json.Marshal(command)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		keyDigest := s.Digest("staff-role-request-key", []byte(keys[0]))
		commandDigest := s.Digest("staff-role-command", body)

		ctx := c.Request.Context()
		result, err := s.ops.ApplyRoleChange(ctx, s.credentials(c), action, command, keyDigest, commandDigest)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		if action == "grant_role" {
			c.JSON(http.StatusCreated, roleGrantResponse(result))
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func readStaffRoleCommand(c *gin.Context, action string) (application.StaffRoleCommand, bool) {
	command := application.StaffRoleCommand{UserID: application.ParseID(c.Param("user_id"))}
	if !command.UserID.Valid {
		return command, false
	}
	allowed := []string{"role", "region_id", "reason"}
	if action == "revoke_role" {
		command.GrantID = application.ParseID(c.Param("role_id"))
		if !command.GrantID.Valid {
			return command, false
		}
		allowed = []string{"confirm", "reason"}
	}
	body, ok := readStaffRoleObject(c, allowed)
	if !ok || json.Unmarshal(body["reason"], &command.Reason) != nil || strings.ContainsFunc(command.Reason, unicode.IsControl) {
		return command, false
	}
	command.Reason = strings.TrimSpace(command.Reason)
	if command.Reason == "" || utf8.RuneCountInString(command.Reason) > 500 {
		return command, false
	}
	if action == "revoke_role" {
		return command, bytes.Equal(body["confirm"], []byte("true"))
	}
	if json.Unmarshal(body["role"], &command.Role) != nil {
		return command, false
	}
	switch command.Role {
	case "admin":
		return command, bytes.Equal(body["region_id"], []byte("null"))
	case "moderator":
		var region string
		if json.Unmarshal(body["region_id"], &region) != nil {
			return command, false
		}
		command.RegionID = application.ParseID(region)
		return command, command.RegionID.Valid
	default:
		return command, false
	}
}

func readStaffRoleObject(c *gin.Context, required []string) (map[string]json.RawMessage, bool) {
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" {
		return nil, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	if err != nil || !utf8.Valid(raw) {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, false
	}
	fields := make(map[string]json.RawMessage, len(required))
	for _, name := range required {
		fields[name] = nil
	}
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		previous, required := fields[name]
		if err != nil || !ok || !required || previous != nil {
			return nil, false
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, false
		}
		fields[name] = value
	}
	for _, value := range fields {
		if value == nil {
			return nil, false
		}
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return nil, false
	}
	_, err = decoder.Token()
	return fields, err == io.EOF
}
