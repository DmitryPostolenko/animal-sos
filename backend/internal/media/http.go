package media

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) Register(api *gin.RouterGroup) {
	api.POST("/cases/:id/uploads", s.create)
	api.POST("/uploads/:id/complete", s.complete)
	api.POST("/media/:id/access", s.openMedia)
	api.GET("/media/:id/stream", s.streamMedia)
	api.DELETE("/media/:id", s.deleteMedia)
}

func fail(c *gin.Context, err error) {
	p := uploadFailure(err)
	httpapi.Problem(c, p.status, p.code, p.retry)
}

func mediaID(c *gin.Context) (pgtype.UUID, bool) {
	c.Header("Cache-Control", "private, no-store")
	var id pgtype.UUID
	raw := c.Param("id")
	if c.Request.URL.RawQuery != "" || len(raw) != 36 || id.Scan(raw) != nil || !strings.EqualFold(id.String(), raw) {
		return pgtype.UUID{}, false
	}
	return id, true
}

func input(c *gin.Context) (pgtype.UUID, string, bool) {
	id, ok := mediaID(c)
	keys := c.Request.Header.Values("Idempotency-Key")
	if !ok || len(keys) != 1 || !validKey.MatchString(keys[0]) {
		return id, "", false
	}
	return id, keys[0], true
}

func readCommand(c *gin.Context) (command, bool) {
	req := command{Sensitivity: "unknown"}
	if !readFields(c, map[string]any{
		"content_type": &req.ContentType, "byte_size": &req.ByteSize,
		"sensitivity": &req.Sensitivity, "suspected_cruelty": &req.SuspectedCruelty,
	}) || req.ByteSize < 1 || req.ByteSize > maxUploadBytes || (req.ContentType != "image/png" && req.ContentType != "image/jpeg") {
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

func (s *Service) create(c *gin.Context) {
	id, key, ok := input(c)
	if !ok {
		fail(c, invalid)
		return
	}
	cmd, ok := readCommand(c)
	if !ok {
		fail(c, invalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	u, err := s.reserve(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id, key, cmd)
	if err != nil {
		fail(c, err)
		return
	}
	url, err := s.store.SignUpload(ctx, u.raw, cmd.ContentType, cmd.ByteSize, u.expires)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, gin.H{"id": u.id, "put_url": url, "required_headers": gin.H{"Content-Type": cmd.ContentType, "Content-Length": strconv.FormatInt(cmd.ByteSize, 10)}, "expires_at": u.expires.UTC(), "max_bytes": cmd.ByteSize})
}

func (s *Service) complete(c *gin.Context) {
	id, key, ok := input(c)
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1))
	if !ok || err != nil || len(body) != 0 {
		fail(c, invalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancel()
	state, err := s.bind(ctx, identity.Bearer(c.Request.Header.Values("Authorization")), id, key)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(202, state)
}
