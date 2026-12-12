package responders

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	db   *pgxpool.Pool
	auth func(pgx.Tx) identity.Access
	key  [32]byte
}

func New(db *pgxpool.Pool, auth func(pgx.Tx) identity.Access, key [32]byte) *Service {
	return &Service{db: db, auth: auth, key: key}
}

type operation func(context.Context, *sqlc.Queries, pgtype.UUID) error

func (s *Service) replayable(name, key string, command any, apply operation) operation {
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

func (s *Service) digest(purpose string, value []byte) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte("responder-" + purpose + "-v1"))
	mac.Write([]byte{0})
	mac.Write(value)
	return mac.Sum(nil)
}

func (command profileApplication) apply(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) error {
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

func profileFailure(err error) (*apiProblem, int) {
	var p *apiProblem
	var retryAfter int
	if !errors.As(err, &p) {
		var pgErr *pgconn.PgError
		if status, code, retry := httpapi.AuthFailure(err); status != 0 {
			p = &apiProblem{status, code}
			if retry > 0 {
				retryAfter = retry
			}
		} else if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			retry := 2
			retryAfter = retry
			p = &apiProblem{409, "REQUEST_IN_PROGRESS"}
		} else {
			p = &apiProblem{503, "PROVIDER_UNAVAILABLE"}
		}
	}
	return p, retryAfter
}

func (s *Service) runProfile(ctx context.Context, credentials identity.Credentials, action operation) (responderProfile, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return responderProfile{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := dbtx.SetLockTimeout(ctx, tx); err != nil {
		return responderProfile{}, err
	}
	q := sqlc.New(tx)
	accountID, err := s.auth(tx).Account(ctx, credentials)
	actor := pgtype.UUID(accountID)
	if err == nil && action != nil {
		err = action(ctx, q, actor)
	}
	if err != nil {
		return responderProfile{}, err
	}
	result, err := ownProfile(ctx, q, actor)
	if err == nil {
		err = tx.Commit(ctx)
	}
	return result, err
}
