package admin

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerDirectory(routes *gin.RouterGroup) {
	routes.GET("/regions", s.listRegions)
	routes.POST("/regions", s.changeRegion(true))
	routes.PATCH("/regions/:id", s.changeRegion(false))
	routes.GET("/contacts", s.listContacts)
	routes.POST("/contacts", s.changeContact("create_contact"))
	routes.PATCH("/contacts/:id", s.changeContact("update_contact"))
	routes.DELETE("/contacts/:id", s.changeContact("remove_contact"))
}

func listDirectory[T any](
	s *Service, c *gin.Context, targetType string,
	readPage directoryReader[T],
	itemID func(T) pgtype.UUID,
) {
	filters, limit, cursor, err := parseDirectoryQuery(c.Request.URL.RawQuery, targetType)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	result, err := loadDirectory(ctx, s, s.credentials(c), filters, targetType, cursor, readPage, limit, itemID)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) newDirectoryRequest(c *gin.Context, operation string, targetID pgtype.UUID, command any) (directoryRequest, error) {
	keys := c.Request.Header.Values("Idempotency-Key")
	if len(keys) != 1 || !staffRoleKeyPattern.MatchString(keys[0]) {
		return directoryRequest{}, errInvalidInput
	}
	body, err := json.Marshal(struct {
		TargetID pgtype.UUID
		Command  any
	}{targetID, command})
	if err != nil {
		return directoryRequest{}, err
	}
	return directoryRequest{
		operation:     operation,
		keyDigest:     s.staffDigest("staff-directory-request-key", []byte(keys[0])),
		commandDigest: s.staffDigest("staff-directory-command", body),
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
