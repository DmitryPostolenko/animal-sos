package admin

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pendingCookie = "__Host-asos-staff-pending"
	sessionCookie = "__Host-asos-staff-session"
	pendingTTL    = 5 * time.Minute
	sessionTTL    = 8 * time.Hour
	stepUpTTL     = 5 * time.Minute
)

var (
	tokenPattern = regexp.MustCompile("^[A-Za-z0-9_-]{43}$")
	otpPattern   = regexp.MustCompile("^[0-9]{6}$")
	uuidPattern  = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")
)

type Service struct {
	db           *pgxpool.Pool
	email        *identity.Service
	origin       string
	key          [32]byte
	factorCipher cipher.AEAD
}

func New(db *pgxpool.Pool, email *identity.Service, origin string, key [32]byte) (*Service, error) {
	s := &Service{db: db, email: email, origin: origin, key: key}
	block, err := aes.NewCipher(s.staffDigest("staff-factor-encryption", nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	s.factorCipher = aead
	return s, nil
}

func (s *Service) Register(api *gin.RouterGroup, mediaStore media.ObjectStore, erasure *deletion.Service) {
	routes := api.Group("/admin", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	routes.POST("/auth/email/challenge", s.challenge)
	routes.POST("/auth/email/verify", s.verifyEmail)
	routes.POST("/auth/mfa/enroll", s.enroll)
	routes.POST("/auth/mfa/verify", s.verifyMFA)
	routes.POST("/auth/step-up", s.stepUp)
	routes.POST("/auth/logout", s.logout)
	routes.GET("/me", s.me)
	s.registerAccess(routes)
	s.registerDirectory(routes)
	s.registerResponders(routes)
	s.registerCases(routes)
	s.registerOperations(routes)
	s.registerReports(routes)
	s.registerModeration(routes)
	routes.GET("/deletion-jobs", s.listDeletionJobs)
	routes.POST("/users/:id/deletion-request", s.requestDeletion(erasure, "user"))
	routes.POST("/cases/:id/deletion-request", s.requestDeletion(erasure, "case"))
	if mediaStore != nil {
		s.registerMedia(routes, mediaStore)
	}
}

// Prune removes only expired temporary staff credentials and replay records.
func Prune(ctx context.Context, db *pgxpool.Pool) error {
	_, err := db.Exec(ctx, "DELETE FROM public.staff_pending WHERE expires_at <= statement_timestamp()")
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "DELETE FROM public.staff_sessions WHERE expires_at <= statement_timestamp()")
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "DELETE FROM public.staff_role_requests WHERE expires_at <= statement_timestamp()")
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "DELETE FROM public.staff_directory_requests WHERE expires_at <= statement_timestamp()")
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "DELETE FROM public.staff_media_grants WHERE expires_at <= statement_timestamp()")
	return err
}

type staffProblem struct {
	status     int
	code       string
	retryAfter int
}

func (p *staffProblem) Error() string { return p.code }

var (
	errInvalidInput       = &staffProblem{status: 400, code: "VALIDATION_FAILED"}
	errAuthRequired       = &staffProblem{status: 401, code: "AUTH_REQUIRED"}
	errChallengeInvalid   = &staffProblem{status: 401, code: "AUTH_CHALLENGE_INVALID"}
	errMfaInvalid         = &staffProblem{status: 401, code: "STAFF_MFA_INVALID"}
	errAccessDenied       = &staffProblem{status: 403, code: "ACCESS_DENIED"}
	errCSRFInvalid        = &staffProblem{status: 403, code: "CSRF_INVALID"}
	errStepUpRequired     = &staffProblem{status: 403, code: "STAFF_STEP_UP_REQUIRED"}
	errEnrollmentConflict = &staffProblem{status: 409, code: "STAFF_ENROLLMENT_CONFLICT"}
)

func writeStaffError(c *gin.Context, err error) {
	var problem *staffProblem
	if !errors.As(err, &problem) {
		problem = &staffProblem{status: 503, code: "PROVIDER_UNAVAILABLE"}
	}
	var retry *int
	if problem.retryAfter > 0 {
		retry = &problem.retryAfter
		c.Header("Retry-After", strconv.Itoa(*retry))
	}
	c.JSON(problem.status, gin.H{"error": gin.H{
		"code":                problem.code,
		"message_key":         "errors." + strings.ToLower(problem.code),
		"request_id":          requestmeta.ID(c),
		"field_errors":        []any{},
		"retry_after_seconds": retry,
	}})
}

func (s *Service) tx(ctx context.Context, apply func(pgx.Tx) error) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	result := apply(tx)
	var denial *staffProblem
	if result != nil && !errors.As(result, &denial) {
		return result
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return result
}

func emailError(err error) error {
	status, code, retry := identity.Problem(err)
	if status != 0 {
		return &staffProblem{status: status, code: code, retryAfter: retry}
	}
	return err
}

func (s *Service) sameOrigin(c *gin.Context) bool {
	values := c.Request.Header.Values("Origin")
	return len(values) == 1 && values[0] == s.origin
}

func (s *Service) staffDigest(purpose string, value []byte) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte(purpose))
	mac.Write([]byte{0})
	mac.Write(value)
	return mac.Sum(nil)
}

func (s *Service) csrf(token string) string {
	return base64.RawURLEncoding.EncodeToString(s.staffDigest("staff-csrf", []byte(token)))
}

func (s *Service) checkCSRF(c *gin.Context, token string) error {
	values := c.Request.Header.Values("X-CSRF-Token")
	if !s.sameOrigin(c) || len(values) != 1 || !hmac.Equal([]byte(values[0]), []byte(s.csrf(token))) {
		return errCSRFInvalid
	}
	return nil
}

func readStaffCookie(c *gin.Context, name string) string {
	cookies := c.Request.CookiesNamed(name)
	if len(cookies) != 1 || !tokenPattern.MatchString(cookies[0].Value) {
		return ""
	}
	return cookies[0].Value
}

func setStaffCookie(c *gin.Context, name, token string, expires time.Time) {
	cookie := &http.Cookie{
		Name: name, Value: token, Path: "/", Expires: expires,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
	if token == "" {
		cookie.Expires = time.Unix(0, 0).UTC()
		cookie.MaxAge = -1
	}
	http.SetCookie(c.Writer, cookie)
}

func newUUID() pgtype.UUID {
	value := pgtype.UUID{Valid: true}
	rand.Read(value.Bytes[:])
	value.Bytes[6] = value.Bytes[6]&0x0f | 0x40
	value.Bytes[8] = value.Bytes[8]&0x3f | 0x80
	return value
}

func readUUID(value string) pgtype.UUID {
	var id pgtype.UUID
	if uuidPattern.MatchString(value) {
		_ = id.Scan(value)
	}
	return id
}

func newStaffToken() string {
	var value [32]byte
	rand.Read(value[:])
	return base64.RawURLEncoding.EncodeToString(value[:])
}

func staffTokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func staffStrings(c *gin.Context, keys ...string) (map[string]string, bool) {
	return identity.ReadStringObject(c, keys...)
}
