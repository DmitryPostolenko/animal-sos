package media

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxUploadBytes int64 = 10 << 20

type service struct {
	db            *pgxpool.Pool
	auth          *identity.Service
	store         ObjectStore
	key           [32]byte
	writesEnabled bool
}

func Register(api *gin.RouterGroup, db *pgxpool.Pool, auth *identity.Service, store ObjectStore, key [32]byte, writesEnabled bool) {
	s := &service{db: db, auth: auth, store: store, key: key, writesEnabled: writesEnabled}
	api.POST("/cases/:id/uploads", s.create)
	api.POST("/uploads/:id/complete", s.complete)
	api.POST("/media/:id/access", s.openMedia)
	api.GET("/media/:id/stream", s.streamMedia)
	api.DELETE("/media/:id", s.deleteMedia)
}

type command struct {
	ContentType      string
	ByteSize         int64
	Sensitivity      string
	SuspectedCruelty bool
}

type State struct {
	ID              pgtype.UUID `json:"id"`
	ProcessingState string      `json:"processing_state"`
	ModerationState string      `json:"moderation_state"`
	Sensitivity     string      `json:"sensitivity"`
}

type problem struct {
	status int
	code   string
	retry  int
}

func (p *problem) Error() string { return p.code }

var (
	invalid           = &problem{400, "VALIDATION_FAILED", 0}
	missing           = &problem{404, "NOT_FOUND", 0}
	readOnly          = &problem{403, "SERVICE_READ_ONLY", 0}
	expired           = &problem{409, "UPLOAD_EXPIRED", 0}
	quota             = &problem{409, "MEDIA_QUOTA_EXCEEDED", 0}
	reused            = &problem{409, "IDEMPOTENCY_KEY_REUSED", 0}
	unavailableObject = &problem{409, "UPLOAD_INCOMPLETE", 0}
	slowDown          = &problem{429, "RATE_LIMITED", 60}
)

func newID() pgtype.UUID {
	var id pgtype.UUID
	rand.Read(id.Bytes[:])
	id.Bytes[6] = id.Bytes[6]&0x0f | 0x40
	id.Bytes[8] = id.Bytes[8]&0x3f | 0x80
	id.Valid = true
	return id
}

func fail(c *gin.Context, err error) {
	var p *problem
	if !errors.As(err, &p) {
		var pgErr *pgconn.PgError
		if status, code, retry := identity.Problem(err); status != 0 {
			p = &problem{status, code, retry}
		} else if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			p = &problem{409, "REQUEST_IN_PROGRESS", 2}
		} else {
			p = &problem{503, "PROVIDER_UNAVAILABLE", 0}
		}
	}
	var retry *int
	if p.retry > 0 {
		retry = &p.retry
		c.Header("Retry-After", strconv.Itoa(p.retry))
	}
	c.JSON(p.status, gin.H{"error": gin.H{"code": p.code, "message_key": "errors." + strings.ToLower(p.code), "field_errors": []any{}, "retry_after_seconds": retry, "request_id": requestmeta.ID(c)}})
}

var validKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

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

func (s *service) digest(domain string, data []byte) []byte {
	m := hmac.New(sha256.New, s.key[:])
	m.Write([]byte(domain))
	m.Write([]byte{0})
	m.Write(data)
	return m.Sum(nil)
}

func (s *service) create(c *gin.Context) {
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
	u, err := s.reserve(c.Request.WithContext(ctx), id, key, cmd)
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

func (s *service) complete(c *gin.Context) {
	id, key, ok := input(c)
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1))
	if !ok || err != nil || len(body) != 0 {
		fail(c, invalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
	defer cancel()
	state, err := s.bind(c.Request.WithContext(ctx), id, key)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(202, state)
}
