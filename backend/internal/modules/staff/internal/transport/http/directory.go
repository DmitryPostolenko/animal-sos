package transport

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

func (s directoryHandler) registerDirectory(routes *gin.RouterGroup) {
	routes.GET("/regions", s.listRegions)
	routes.POST("/regions", s.changeRegion(true))
	routes.PATCH("/regions/:id", s.changeRegion(false))
	routes.GET("/contacts", s.listContacts)
	routes.POST("/contacts", s.changeContact("create_contact"))
	routes.PATCH("/contacts/:id", s.changeContact("update_contact"))
	routes.DELETE("/contacts/:id", s.changeContact("remove_contact"))
}

func (s shared) newDirectoryRequest(c *gin.Context, operation string, targetID value.ID, command any) (application.Request, error) {
	keys := c.Request.Header.Values("Idempotency-Key")
	if len(keys) != 1 || !application.StaffRoleKeyPattern.MatchString(keys[0]) {
		return application.Request{}, application.ErrInvalidInput
	}
	body, err := json.Marshal(struct {
		TargetID value.ID
		Command  any
	}{targetID, command})
	if err != nil {
		return application.Request{}, err
	}
	return application.Request{
		Operation:     operation,
		KeyDigest:     s.Digest("staff-directory-request-key", []byte(keys[0])),
		CommandDigest: s.Digest("staff-directory-command", body),
	}, nil
}

func readDirectoryObject(c *gin.Context, maxBytes int64, required, optional, nullable []string, dst any) bool {
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" {
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes))
	if err != nil || !utf8.Valid(raw) {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool, len(required)+len(optional))
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || seen[name] || (!slices.Contains(required, name) && !slices.Contains(optional, name)) {
			return false
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil || (bytes.Equal(value, []byte("null")) && !slices.Contains(nullable, name)) {
			return false
		}
		seen[name] = true
	}
	for _, name := range required {
		if !seen[name] {
			return false
		}
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return false
	}
	_, err = decoder.Token()
	return err == io.EOF && json.Unmarshal(raw, dst) == nil
}
