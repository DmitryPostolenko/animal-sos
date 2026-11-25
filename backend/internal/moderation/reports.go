package moderation

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type service struct {
	db   *pgxpool.Pool
	auth *identity.Service
	key  [32]byte
}

type receipt struct {
	ID     pgtype.UUID `json:"id"`
	Status string      `json:"status"`
}

type command struct {
	TargetType  string
	ID          pgtype.UUID
	Reason      string
	Explanation *string
}

func Register(api *gin.RouterGroup, db *pgxpool.Pool, auth *identity.Service, key [32]byte) {
	s := &service{db: db, auth: auth, key: key}
	api.POST("/reports", s.handle("submit"))
	api.POST("/reports/:id/appeal", s.handle("appeal"))
}

func Prune(ctx context.Context, db *pgxpool.Pool) error {
	_, err := db.Exec(ctx, "DELETE FROM public.report_requests WHERE expires_at<=statement_timestamp()")
	return err
}

var (
	keyPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	invalid     = errors.New("VALIDATION_FAILED")
	conflict    = errors.New("TRANSITION_NOT_ALLOWED")
	reused      = errors.New("IDEMPOTENCY_KEY_REUSED")
	rateLimited = errors.New("RATE_LIMITED")
)

func parseID(raw string) pgtype.UUID {
	var id pgtype.UUID
	if len(raw) != 36 || id.Scan(raw) != nil || !strings.EqualFold(id.String(), raw) {
		return pgtype.UUID{}
	}
	return id
}

func readCommand(c *gin.Context, operation string) (command, bool) {
	var cmd command
	fields := []string{"explanation"}
	if operation == "submit" {
		fields = append(fields, "target_type", "target_id", "reason")
	}
	body, ok := identity.ReadStringObjectLimit(c, 16<<10, fields...)
	if !ok || c.Request.URL.RawQuery != "" {
		return cmd, false
	}
	if text, supplied := body["explanation"]; supplied {
		if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 1000 || strings.ContainsFunc(text, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
		}) {
			return cmd, false
		}
		cmd.Explanation = &text
	}
	if operation == "appeal" {
		cmd.ID = parseID(c.Param("id"))
		return cmd, cmd.ID.Valid && cmd.Explanation != nil
	}
	cmd.ID = parseID(body["target_id"])
	cmd.TargetType = body["target_type"]
	cmd.Reason = body["reason"]
	return cmd, cmd.ID.Valid && slices.Contains([]string{"case", "media", "message", "user"}, cmd.TargetType) &&
		slices.Contains([]string{"shock_content", "unrelated_content", "violence_or_threats", "personal_data", "spam_or_fraud", "incorrect_information", "other"}, cmd.Reason)
}

func (s *service) handle(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		cmd, ok := readCommand(c, operation)
		keys := c.Request.Header.Values("Idempotency-Key")
		if !ok || len(keys) != 1 || !keyPattern.MatchString(keys[0]) {
			fail(c, invalid)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		var out receipt
		err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='1500ms'"); err != nil {
				return err
			}
			actor, err := s.auth.ActiveAccountInTx(c.Request.WithContext(ctx), sqlc.New(tx))
			if err != nil {
				return err
			}
			out, err = s.apply(ctx, tx, actor, operation, keys[0], cmd)
			return err
		})
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusCreated, out)
	}
}

func (s *service) digest(domain string, data []byte) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte(domain))
	mac.Write([]byte{0})
	mac.Write(data)
	return mac.Sum(nil)
}

func (s *service) apply(ctx context.Context, tx pgx.Tx, actor pgtype.UUID, operation, key string, cmd command) (receipt, error) {
	var out receipt
	// Both auth and replay live under the current actor's account lock.
	var caseID, region, decision pgtype.UUID
	var err error
	if operation == "submit" {
		caseID, region, err = reportTarget(ctx, tx, actor, cmd)
	} else {
		err = tx.QueryRow(ctx, `SELECT current_decision_id FROM public.reports
            WHERE id=$1 AND reporter_id=$2 FOR UPDATE`, cmd.ID, actor).Scan(&decision)
	}
	if err != nil {
		return out, err
	}
	data, err := json.Marshal(cmd)
	if err != nil {
		return out, err
	}
	kd, cd := s.digest("report-key-v1", []byte(key)), s.digest("report-command-v1", data)
	var previous []byte
	var result pgtype.UUID
	err = tx.QueryRow(ctx, `SELECT result_id,command_digest FROM public.report_requests WHERE actor_id=$1
        AND operation=$2 AND key_digest=$3 AND expires_at>clock_timestamp()`, actor, operation, kd).Scan(&result, &previous)
	if err == nil {
		if !hmac.Equal(previous, cd) {
			return out, reused
		}
		query := `SELECT id,status FROM public.reports WHERE id=$1 AND reporter_id=$2`
		if operation == "appeal" {
			query = `SELECT a.id,a.status FROM public.report_appeals a JOIN public.reports r ON r.id=a.report_id WHERE a.id=$1 AND r.reporter_id=$2`
		}
		err = tx.QueryRow(ctx, query, result, actor).Scan(&out.ID, &out.Status)
		return out, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if operation == "submit" {
		var limited bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.reports WHERE reporter_id=$1
            AND created_at>clock_timestamp()-interval '1 minute' LIMIT 1 OFFSET 29)`, actor).Scan(&limited)
		if err != nil {
			return out, err
		}
		if limited {
			return out, rateLimited
		}
		err = tx.QueryRow(ctx, `INSERT INTO public.reports(reporter_id,region_id,case_id,target_type,target_id,category,explanation)
            VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id,status`, actor, region, caseID, cmd.TargetType, cmd.ID, cmd.Reason, cmd.Explanation).Scan(&out.ID, &out.Status)
	} else {
		if !decision.Valid {
			return out, conflict
		}
		err = tx.QueryRow(ctx, `INSERT INTO public.report_appeals(report_id,decision_id,explanation)
            VALUES($1,$2,$3) ON CONFLICT (decision_id) DO NOTHING RETURNING id,status`, cmd.ID, decision, cmd.Explanation).Scan(&out.ID, &out.Status)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, conflict
		}
	}
	if err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO public.report_requests(actor_id,operation,key_digest,command_digest,result_id)
        VALUES($1,$2,$3,$4,$5) ON CONFLICT(actor_id,operation,key_digest) DO UPDATE
        SET command_digest=EXCLUDED.command_digest,result_id=EXCLUDED.result_id,expires_at=EXCLUDED.expires_at`, actor, operation, kd, cd, out.ID)
	return out, err
}

func fail(c *gin.Context, err error) {
	code, status, retry := "PROVIDER_UNAVAILABLE", 503, 0
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, invalid):
		code, status = invalid.Error(), 400
	case errors.Is(err, pgx.ErrNoRows):
		code, status = "NOT_FOUND", 404
	case errors.Is(err, reused), errors.Is(err, conflict):
		code, status = err.Error(), 409
	case errors.Is(err, rateLimited):
		code, status, retry = rateLimited.Error(), 429, 60
	case errors.As(err, &pgErr) && pgErr.Code == "55P03":
		code, status, retry = "REQUEST_IN_PROGRESS", 409, 2
	default:
		if n, k, r := identity.Problem(err); n != 0 {
			status, code, retry = n, k, r
		}
	}
	var after *int
	if retry > 0 {
		after = &retry
		c.Header("Retry-After", strconv.Itoa(retry))
	}
	id := pgtype.UUID{Valid: true}
	rand.Read(id.Bytes[:])
	id.Bytes[6] = id.Bytes[6]&0x0f | 0x40
	id.Bytes[8] = id.Bytes[8]&0x3f | 0x80
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message_key": "errors." + strings.ToLower(code), "request_id": id.String(), "field_errors": []any{}, "retry_after_seconds": after}})
}
