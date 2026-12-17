package transport

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	Reserve  command.Reserve
	Complete command.Complete
	Open     command.Open
	Stream   query.Stream
	Remove   command.Remove
}

func (s Handler) Register(api *gin.RouterGroup) {
	api.POST("/cases/:id/uploads", s.create)
	api.POST("/uploads/:id/complete", s.complete)
	api.POST("/media/:id/access", s.openMedia)
	api.GET("/media/:id/stream", s.streamMedia)
	api.DELETE("/media/:id", s.deleteMedia)
}

var validKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func mediaID(c *gin.Context) (value.ID, bool) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	return id, id.Valid && c.Request.URL.RawQuery == ""
}

func input(c *gin.Context) (value.ID, string, bool) {
	id, ok := mediaID(c)
	keys := c.Request.Header.Values("Idempotency-Key")
	if !ok || len(keys) != 1 || !validKey.MatchString(keys[0]) {
		return id, "", false
	}
	return id, keys[0], true
}

func readCommand(c *gin.Context) (command.Input, bool) {
	req := command.Input{Sensitivity: "unknown"}
	if !readFields(c, map[string]any{
		"content_type": &req.ContentType, "byte_size": &req.ByteSize,
		"sensitivity": &req.Sensitivity, "suspected_cruelty": &req.SuspectedCruelty,
	}) || req.ByteSize < 1 || req.ByteSize > application.MaxUploadBytes || (req.ContentType != "image/png" && req.ContentType != "image/jpeg") {
		return req, false
	}
	switch req.Sensitivity {
	case "unknown", "non_graphic", "sensitive", "extreme", "prohibited":
		return req, true
	default:
		return req, false
	}
}

func readFields(c *gin.Context, fields map[string]any) bool {
	typ, _, err := mime.ParseMediaType(c.Request.Header.Get("Content-Type"))
	if err != nil || typ != "application/json" {
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 2048))
	if first, err := d.Token(); err != nil || first != json.Delim('{') {
		return false
	}
	for d.More() {
		tok, err := d.Token()
		name, ok := tok.(string)
		if err != nil || !ok {
			return false
		}
		dst, found := fields[name]
		if !found {
			return false
		}
		delete(fields, name)
		var raw json.RawMessage
		if d.Decode(&raw) != nil || string(raw) == "null" || json.Unmarshal(raw, dst) != nil {
			return false
		}
	}
	if last, err := d.Token(); err != nil || last != json.Delim('}') {
		return false
	}
	_, err = d.Token()
	return err == io.EOF
}

func (s Handler) create(c *gin.Context) {
	id, key, ok := input(c)
	if !ok {
		fail(c, application.ErrInvalid)
		return
	}
	cmd, ok := readCommand(c)
	if !ok {
		fail(c, application.ErrInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	u, err := s.Reserve.Execute(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id, key, cmd)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, gin.H{"id": u.ID, "put_url": u.URL, "required_headers": gin.H{"Content-Type": cmd.ContentType, "Content-Length": strconv.FormatInt(cmd.ByteSize, 10)}, "expires_at": u.Expires, "max_bytes": cmd.ByteSize})
}

// Gin unwraps to the underlying net/http writer. Set the deadline before
// starting work so an unsupported writer cannot silently lose a committed reply.
func allowResponse(c *gin.Context, budget time.Duration) bool {
	if err := http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(budget)); err != nil {
		fail(c, err)
		return false
	}
	return true
}

func (s Handler) complete(c *gin.Context) {
	id, key, ok := input(c)
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1))
	if !ok || err != nil || len(body) != 0 {
		fail(c, application.ErrInvalid)
		return
	}
	const completionTimeout = 45 * time.Second
	if !allowResponse(c, completionTimeout+5*time.Second) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), completionTimeout)
	defer cancel()
	state, err := s.Complete.Execute(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id, key)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(202, describeState(state))
}

type stateResponse struct {
	ID              value.ID `json:"id"`
	ProcessingState string   `json:"processing_state"`
	ModerationState string   `json:"moderation_state"`
	Sensitivity     string   `json:"sensitivity"`
}

func describeState(state command.State) stateResponse {
	return stateResponse{
		ID: state.ID, ProcessingState: state.ProcessingState,
		ModerationState: state.ModerationState, Sensitivity: state.Sensitivity,
	}
}
