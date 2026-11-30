package responders

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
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

func Register(api *gin.RouterGroup, db *pgxpool.Pool, auth *identity.Service, key [32]byte) {
	s := &service{db: db, auth: auth, key: key}
	api.POST("/responders/application", s.apply)
	api.POST("/me/pilot-onboarding", s.onboard)
	api.GET("/me/responder-profile", s.getProfile)
	api.PATCH("/me/responder-profile", s.patchProfile)
}

type operation func(context.Context, *sqlc.Queries, pgtype.UUID) error

func (s *service) apply(c *gin.Context) {
	raw, key, ok := readCommand(c)
	command, valid := readApplication(raw)
	if !ok || !valid {
		writeProblem(c, invalidInput)
		return
	}
	s.profile(c, http.StatusCreated, s.replayable("apply", key, command, command.apply))
}

func (s *service) getProfile(c *gin.Context) {
	if c.Request.URL.RawQuery != "" {
		writeProblem(c, invalidInput)
		return
	}
	s.profile(c, http.StatusOK, nil)
}

func (s *service) patchProfile(c *gin.Context) {
	raw, key, ok := readCommand(c)
	command, valid := readPatch(raw)
	if !ok || !valid {
		writeProblem(c, invalidInput)
		return
	}
	s.profile(c, http.StatusOK, s.replayable("update_profile", key, command, command.apply))
}

func (s *service) profile(c *gin.Context, status int, action operation) {
	c.Header("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeProblem(c, err)
		return
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '1500ms'"); err != nil {
		writeProblem(c, err)
		return
	}
	q := sqlc.New(tx)
	actor, err := s.auth.ActiveAccountInTx(c.Request.WithContext(ctx), q)
	if err == nil && action != nil {
		err = action(ctx, q, actor)
	}
	if err != nil {
		writeProblem(c, err)
		return
	}
	result, err := ownProfile(ctx, q, actor)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		writeProblem(c, err)
		return
	}
	c.JSON(status, result)
}

func (s *service) replayable(name, key string, command any, apply operation) operation {
	return func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) error {
		payload, err := json.Marshal(command)
		if err != nil {
			return err
		}
		keyDigest := s.digest("request-key", []byte(key))
		commandDigest := s.digest("command", payload)
		previous, err := q.FindResponderRequest(ctx, sqlc.FindResponderRequestParams{
			AccountID: actor, Operation: name, KeyDigest: keyDigest,
		})
		if err == nil {
			if !hmac.Equal(previous, commandDigest) {
				return reusedKey
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := apply(ctx, q, actor); err != nil {
			return err
		}
		return q.RecordResponderRequest(ctx, sqlc.RecordResponderRequestParams{
			AccountID: actor, Operation: name, KeyDigest: keyDigest, CommandDigest: commandDigest,
		})
	}
}

func (s *service) digest(purpose string, value []byte) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte("responder-" + purpose + "-v1"))
	mac.Write([]byte{0})
	mac.Write(value)
	return mac.Sum(nil)
}

func (command application) apply(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) error {
	current, err := q.LockResponderProfileStatus(ctx, actor)
	if err == nil && current.VerificationStatus != "not_applied" && current.VerificationStatus != "rejected" {
		return applicationConflict
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if current.OrdinaryAccess && current.RegionID != command.RegionID {
		return outsideArea
	}
	if err := validateArea(ctx, q, command.RegionID, *command.AreaCenter, command.RadiusM); err != nil {
		return err
	}
	return q.SubmitResponderApplication(ctx, sqlc.SubmitResponderApplicationParams{
		UserID: actor, RegionID: command.RegionID, DisplayName: optionalText(&command.DisplayName),
		OrganizationName: optionalText(command.OrganizationName),
		ContactType:      optionalText(&command.Contact.Type), ContactValue: optionalText(&command.Contact.Value),
		AnimalTypes: command.AnimalTypes, Capabilities: command.Capabilities,
		Availability: command.Availability,
		Lon:          command.AreaCenter.Lon, Lat: command.AreaCenter.Lat,
		RadiusM: pgtype.Int4{Int32: command.RadiusM, Valid: true},
	})
}

func (command profilePatch) apply(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) error {
	current, err := q.LockResponderProfileStatus(ctx, actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return applicationConflict
	}
	if err != nil {
		return err
	}
	mayProposeArea := current.VerificationStatus == "pending_review" || current.VerificationStatus == "approved"
	ordinaryOnly := current.OrdinaryAccess && current.VerificationStatus != "suspended"
	if !mayProposeArea && (!ordinaryOnly || command.AreaCenter != nil) {
		return applicationConflict
	}
	input := sqlc.UpdateResponderPreferencesParams{UserID: actor, Availability: optionalText(command.Availability)}
	if command.AreaCenter != nil {
		if err := validateArea(ctx, q, current.RegionID, *command.AreaCenter, *command.RadiusM); err != nil {
			return err
		}
		input.Lon = pgtype.Float8{Float64: command.AreaCenter.Lon, Valid: true}
		input.Lat = pgtype.Float8{Float64: command.AreaCenter.Lat, Valid: true}
		input.RadiusM = pgtype.Int4{Int32: *command.RadiusM, Valid: true}
	}
	if command.Preferences != nil {
		input.NewCasePush = pgtype.Bool{Bool: *command.Preferences.NewCasePush, Valid: true}
	}
	return q.UpdateResponderPreferences(ctx, input)
}

func validateArea(ctx context.Context, q *sqlc.Queries, region pgtype.UUID, center geo.Point, radius int32) error {
	_, err := q.ValidateResponderArea(ctx, sqlc.ValidateResponderAreaParams{
		RegionID: region, RadiusM: radius, Lon: center.Lon, Lat: center.Lat,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return outsideArea
	}
	return err
}

func optionalText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

type apiProblem struct {
	status int
	code   string
}

func (e *apiProblem) Error() string { return e.code }

var (
	invalidInput        = &apiProblem{400, "VALIDATION_FAILED"}
	outsideArea         = &apiProblem{400, "OUTSIDE_SERVICE_AREA"}
	reusedKey           = &apiProblem{409, "IDEMPOTENCY_KEY_REUSED"}
	applicationConflict = &apiProblem{409, "RESPONDER_APPLICATION_CONFLICT"}
)

func writeProblem(c *gin.Context, err error) {
	c.Header("Cache-Control", "private, no-store")
	var p *apiProblem
	var retryAfter *int
	if !errors.As(err, &p) {
		var pgErr *pgconn.PgError
		if status, code, retry := identity.Problem(err); status != 0 {
			p = &apiProblem{status, code}
			if retry > 0 {
				retryAfter = &retry
			}
		} else if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			retry := 2
			retryAfter = &retry
			p = &apiProblem{409, "REQUEST_IN_PROGRESS"}
		} else {
			p = &apiProblem{503, "PROVIDER_UNAVAILABLE"}
		}
	}
	if retryAfter != nil {
		c.Header("Retry-After", strconv.Itoa(*retryAfter))
	}
	c.JSON(p.status, gin.H{"error": gin.H{
		"code": p.code, "message_key": "errors." + strings.ToLower(p.code),
		"request_id": requestmeta.ID(c), "field_errors": []any{}, "retry_after_seconds": retryAfter,
	}})
}
