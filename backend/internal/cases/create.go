package cases

import (
	"context"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	PublicationLimit  = 5
	publicationWindow = time.Hour
	caseRequestKeyTTL = 24 * time.Hour
)

type Config struct {
	ReportsEnabled  bool
	TermsVersion    string
	PrivacyVersion  string
	UGCRulesVersion string
	CreateKey       [32]byte
	DeviceTokens    *notifications.DeviceTokenCodec
}

type createDigests struct {
	key     []byte
	command []byte
	draft   []byte
}

type service struct {
	db     *pgxpool.Pool
	auth   *identity.Service
	cfg    Config
	cursor cipher.AEAD
}

func Register(api *gin.RouterGroup, db *pgxpool.Pool, auth *identity.Service, cfg Config) error {
	s := &service{db: db, auth: auth, cfg: cfg}
	cursor, err := newCaseCursor(s.digest("case-cursor-key-v1", nil))
	if err != nil {
		return err
	}
	s.cursor = cursor
	api.GET("/cases", s.listPublic)
	api.GET("/cases/possible-duplicates", s.listPossibleDuplicates)
	api.POST("/cases/:id/follow", s.followCase)
	api.DELETE("/cases/:id/follow", s.unfollowCase)
	api.POST("/cases/:id/observations", s.addObservation)
	api.POST("/cases/:id/claim", s.claimCase)
	api.POST("/cases/:id/release", s.releaseCase)
	api.POST("/cases", s.create)
	api.GET("/cases/:id", s.getDetail)
	api.GET("/cases/:id/events", s.listEvents)
	api.GET("/cases/:id/messages", s.listCaseMessages)
	api.POST("/cases/:id/messages", s.sendCaseMessage)
	api.PATCH("/cases/:id", s.update)
	api.POST("/devices", s.registerDevice)
	api.DELETE("/devices/:id", s.unregisterDevice)
	api.GET("/notifications", s.listNotifications)
	api.GET("/notifications/:id", s.getNotification)
	api.POST("/notifications/:id/read", s.markNotificationRead)
	api.POST("/blocks", s.blockUser)
	api.DELETE("/blocks/:user_id", s.unblockUser)
	api.GET("/me/cases", s.listMine)
	api.GET("/responder/cases", s.listResponderCases)
	s.registerLifecycle(api)
	return nil
}

type caseProblem struct {
	status     int
	code       string
	retryAfter int
}

func (p *caseProblem) Error() string { return p.code }

var (
	invalidInput    = &caseProblem{status: 400, code: "VALIDATION_FAILED"}
	outsideCoverage = &caseProblem{status: 400, code: "OUTSIDE_SERVICE_AREA"}
	readOnly        = &caseProblem{status: 403, code: "SERVICE_READ_ONLY"}
	notFound        = &caseProblem{status: 404, code: "NOT_FOUND"}
	docsChanged     = &caseProblem{status: 409, code: "DOCUMENT_VERSION_CONFLICT"}
	keyReused       = &caseProblem{status: 409, code: "IDEMPOTENCY_KEY_REUSED"}
	draftReused     = &caseProblem{status: 409, code: "CLIENT_REQUEST_ID_REUSED"}
	inProgress      = &caseProblem{status: 409, code: "REQUEST_IN_PROGRESS", retryAfter: 2}
	unavailable     = &caseProblem{status: 503, code: "PROVIDER_UNAVAILABLE"}
)

func (s *service) create(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	command, key, valid := readCreate(c)
	if !valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	c.Request = c.Request.WithContext(ctx)

	result, err := s.publish(c.Request, command, key)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (s *service) publish(request *http.Request, command createCommand, key string) (query.ParticipantCase, error) {
	payload, err := json.Marshal(command)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	digests := createDigests{
		key:     s.digest("case-create-http-key-v1", []byte(key)),
		command: s.digest("case-create-http-command-v1", payload),
		draft:   s.digest("case-create-draft-command-v1", payload),
	}
	ctx := request.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	defer tx.Rollback(ctx)
	// A concurrent request can finish and become a replay. Bound lock waits
	// so a client can retry the same command when another transaction runs long.
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '1500ms'"); err != nil {
		return query.ParticipantCase{}, err
	}
	queries := sqlc.New(tx)
	author, err := s.auth.ActiveAccountInTx(request, queries)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	at, err := queries.CasePublicationClock(ctx)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	caseID, err := s.resolveCreate(ctx, tx, queries, author, command, at, digests)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	result, err := ownCaseView(ctx, queries, caseID, author)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return query.ParticipantCase{}, err
	}
	return result, nil
}

func (s *service) resolveCreate(
	ctx context.Context, tx pgx.Tx, queries *sqlc.Queries, author pgtype.UUID, command createCommand,
	at pgtype.Timestamptz, digests createDigests,
) (pgtype.UUID, error) {
	replay, err := queries.FindCaseCreateRequest(ctx, sqlc.FindCaseCreateRequestParams{
		AccountID: author, KeyDigest: digests.key, At: at,
	})
	if err == nil {
		if !hmac.Equal(replay.CommandDigest, digests.command) {
			return pgtype.UUID{}, keyReused
		}
		return replay.CaseID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, err
	}

	draft, err := queries.FindCaseByDraft(ctx, sqlc.FindCaseByDraftParams{
		AuthorID: author, ClientRequestID: command.ClientRequestID,
	})
	var caseID pgtype.UUID
	switch {
	case err == nil:
		if !hmac.Equal(draft.CreateDigest, digests.draft) {
			return pgtype.UUID{}, draftReused
		}
		caseID = draft.ID
	case errors.Is(err, pgx.ErrNoRows):
		caseID, err = s.insertCase(ctx, tx, queries, author, command, at, digests.draft)
		if err != nil {
			return pgtype.UUID{}, err
		}
	default:
		return pgtype.UUID{}, err
	}

	if err := queries.DeleteExpiredCaseCreateKey(ctx, sqlc.DeleteExpiredCaseCreateKeyParams{
		AccountID: author, KeyDigest: digests.key, At: at,
	}); err != nil {
		return pgtype.UUID{}, err
	}
	return caseID, queries.RecordCaseCreation(ctx, sqlc.RecordCaseCreationParams{
		AccountID: author, KeyDigest: digests.key, CommandDigest: digests.command, CaseID: caseID,
		ExpiresAt: pgtype.Timestamptz{Time: at.Time.Add(caseRequestKeyTTL), Valid: true},
	})
}

func (s *service) insertCase(
	ctx context.Context, tx pgx.Tx, queries *sqlc.Queries, author pgtype.UUID,
	command createCommand, at pgtype.Timestamptz, digest []byte,
) (pgtype.UUID, error) {
	if !s.cfg.ReportsEnabled {
		return pgtype.UUID{}, readOnly
	}
	if command.UGCRulesVersion != s.cfg.UGCRulesVersion {
		return pgtype.UUID{}, docsChanged
	}
	accepted, err := queries.HasCurrentCaseDocuments(ctx, sqlc.HasCurrentCaseDocumentsParams{
		AccountID: author, TermsVersion: s.cfg.TermsVersion, PrivacyVersion: s.cfg.PrivacyVersion,
	})
	if err != nil {
		return pgtype.UUID{}, err
	}
	if !accepted {
		return pgtype.UUID{}, docsChanged
	}
	if command.ObservedAt.After(at.Time.Add(5 * time.Minute)) {
		return pgtype.UUID{}, invalidInput
	}
	region, err := geo.ResolveRegion(ctx, tx, command.Location.Point, pgtype.UUID{})
	if errors.Is(err, geo.ErrOutsideCoverage) {
		return pgtype.UUID{}, outsideCoverage
	}
	if err != nil {
		return pgtype.UUID{}, err
	}
	if command.RelatedCaseID.Valid {
		_, err := queries.FindVisibleRelatedCase(ctx, sqlc.FindVisibleRelatedCaseParams{ID: command.RelatedCaseID, AuthorID: author})
		if errors.Is(err, pgx.ErrNoRows) {
			return pgtype.UUID{}, notFound
		}
		if err != nil {
			return pgtype.UUID{}, err
		}
	}
	if err := checkPublicationLimit(ctx, queries, author, at.Time); err != nil {
		return pgtype.UUID{}, err
	}

	visibility, eventVisibility := "listed", "public"
	if command.Situation == "suspected_cruelty" {
		visibility, eventVisibility = "restricted", "participant"
	}
	sensitive := omitsPublicPoint(visibility, command.AnimalType)
	projected, err := geo.ProjectPublicPoint(ctx, tx, region, command.Location.Point, sensitive)
	if err != nil {
		return pgtype.UUID{}, err
	}
	id, err := queries.InsertPublishedCase(ctx, sqlc.InsertPublishedCaseParams{
		AuthorID: author, ClientRequestID: command.ClientRequestID, CreateDigest: digest,
		UgcRulesVersion: command.UGCRulesVersion, RegionID: region, RelatedCaseID: command.RelatedCaseID,
		AnimalType: command.AnimalType, Situation: command.Situation, Observations: command.Observations,
		Urgency: command.Urgency, Visibility: visibility,
		ObservedAt: pgtype.Timestamptz{Time: command.ObservedAt, Valid: true}, CreatedAt: at,
	})
	if err != nil {
		return pgtype.UUID{}, err
	}
	location := sqlc.InsertPublishedLocationParams{
		CaseID: id, Lat: command.Location.Lat, Lon: command.Location.Lon, Source: command.Location.Source,
		PrivateLandmark: nullableText(command.PrivateLandmark), UpdatedAt: at,
	}
	if command.Location.AccuracyM != nil {
		location.AccuracyM = pgtype.Float8{Float64: *command.Location.AccuracyM, Valid: true}
	}
	if projected != nil {
		location.PublicLon = pgtype.Float8{Float64: projected.Lon, Valid: true}
		location.PublicLat = pgtype.Float8{Float64: projected.Lat, Valid: true}
	}
	if err := queries.InsertPublishedLocation(ctx, location); err != nil {
		return pgtype.UUID{}, err
	}
	if err := queries.InsertPublishedDetails(ctx, sqlc.InsertPublishedDetailsParams{
		CaseID: id, Description: nullableText(command.Description), ReporterIsNearby: command.ReporterIsNearby,
	}); err != nil {
		return pgtype.UUID{}, err
	}
	event, err := queries.InsertCaseCreatedEvent(ctx, sqlc.InsertCaseCreatedEventParams{
		CaseID: id, ActorID: author, VisibilityClass: eventVisibility, CreatedAt: at,
	})
	if err != nil {
		return pgtype.UUID{}, err
	}
	return id, queries.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
}

func checkPublicationLimit(ctx context.Context, queries *sqlc.Queries, author pgtype.UUID, now time.Time) error {
	recent, err := queries.RecentPublications(ctx, sqlc.RecentPublicationsParams{
		AuthorID: author, After: pgtype.Timestamptz{Time: now.Add(-publicationWindow), Valid: true},
	})
	if err != nil {
		return err
	}
	if recent.Total < PublicationLimit {
		return nil
	}
	remaining := recent.Oldest.Time.Add(publicationWindow).Sub(now)
	retry := max(1, int((remaining+time.Second-1)/time.Second))
	return &caseProblem{status: http.StatusTooManyRequests, code: "RATE_LIMITED", retryAfter: retry}
}

func (s *service) digest(purpose string, data []byte) []byte {
	mac := hmac.New(sha256.New, s.cfg.CreateKey[:])
	mac.Write([]byte(purpose + "\x00"))
	mac.Write(data)
	return mac.Sum(nil)
}

func nullableText(text *string) pgtype.Text {
	if text == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *text, Valid: true}
}

func writeCaseProblem(c *gin.Context, err error) {
	var problem *caseProblem
	if !errors.As(err, &problem) {
		var pgErr *pgconn.PgError
		if status, code, retry := identity.Problem(err); status != 0 {
			problem = &caseProblem{status: status, code: code, retryAfter: retry}
		} else if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			problem = inProgress
		} else {
			problem = unavailable
		}
	}
	var retry *int
	if problem.retryAfter > 0 {
		retry = &problem.retryAfter
		c.Header("Retry-After", strconv.Itoa(*retry))
	}
	c.JSON(problem.status, gin.H{"error": gin.H{
		"code": problem.code, "message_key": "errors." + strings.ToLower(problem.code),
		"request_id": requestmeta.ID(c), "field_errors": []any{}, "retry_after_seconds": retry,
	}})
}
