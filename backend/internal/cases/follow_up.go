package cases

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	followOperation      = "case.follow"
	observationOperation = "case.observation"
)

type observationCommand struct {
	Observations []string  `json:"observations"`
	ObservedAt   time.Time `json:"observed_at"`
	PrivateNote  *string   `json:"private_note"`
}

type witnessReceipt struct {
	ID        pgtype.UUID `json:"id"`
	CaseID    pgtype.UUID `json:"case_id"`
	CreatedAt time.Time   `json:"created_at"`
}

func (s *service) followCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	key, valid := readCaseKey(c)
	if !id.Valid || !valid || !emptyFollowRequest(c.Request) {
		writeCaseProblem(c, invalidInput)
		return
	}
	if _, err := s.writeFollowUp(c.Request, id, key, nil, false); err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *service) unfollowCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || !emptyFollowRequest(c.Request) {
		writeCaseProblem(c, invalidInput)
		return
	}
	if _, err := s.writeFollowUp(c.Request, id, "", nil, true); err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func emptyFollowRequest(request *http.Request) bool {
	if request.URL.RawQuery != "" || request.ContentLength > 0 {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, 1))
	return err == nil && len(body) == 0
}

func (s *service) addObservation(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	raw, key, valid := readCaseCommand(c)
	if !id.Valid || !valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	observation, valid := parseObservation(raw)
	if !valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	result, err := s.writeFollowUp(c.Request, id, key, &observation, false)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func parseObservation(raw []byte) (observationCommand, bool) {
	var command observationCommand
	var timestamp string
	if !decodeCreateObject(raw, map[string]createField{
		"observations": {target: &command.Observations},
		"observed_at":  {target: &timestamp},
		"private_note": {target: &command.PrivateNote, optional: true},
	}) || !normalizeObservations(command.Observations) || !validPrivateText(command.PrivateNote, 2000) {
		return observationCommand{}, false
	}
	if command.PrivateNote != nil {
		trimmed := strings.TrimSpace(*command.PrivateNote)
		if trimmed == "" {
			return observationCommand{}, false
		}
		command.PrivateNote = &trimmed
	}
	var valid bool
	command.ObservedAt, valid = parseObservationTime(timestamp)
	return command, valid && (len(command.Observations) > 0 || command.PrivateNote != nil)
}

func (s *service) writeFollowUp(
	request *http.Request, id pgtype.UUID, key string, observation *observationCommand, remove bool,
) (witnessReceipt, error) {
	ctx, cancel := context.WithTimeout(request.Context(), 4*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return witnessReceipt{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '1500ms'"); err != nil {
		return witnessReceipt{}, err
	}
	q := sqlc.New(tx)
	actor, err := s.auth.ActiveAccountInTx(request.WithContext(ctx), q)
	if err != nil {
		return witnessReceipt{}, err
	}
	if remove {
		// Unfollowing confirms only the caller's preference, even when the case disappeared.
		if err := q.RemoveCaseFollow(ctx, sqlc.RemoveCaseFollowParams{CaseID: id, UserID: actor}); err != nil {
			return witnessReceipt{}, err
		}
		return witnessReceipt{}, tx.Commit(ctx)
	}
	result, err := s.saveFollowUp(ctx, q, id, actor, key, observation)
	if err != nil {
		return witnessReceipt{}, err
	}
	return result, tx.Commit(ctx)
}

func (s *service) saveFollowUp(
	ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID, key string, observation *observationCommand,
) (witnessReceipt, error) {
	status, err := q.LockPublicCaseForFollowUp(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return witnessReceipt{}, notFound
	}
	if err != nil {
		return witnessReceipt{}, err
	}
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return witnessReceipt{}, err
	}
	operation, source := followOperation, "direct"
	if observation != nil {
		operation, source = observationOperation, "observation"
	}
	payload, err := json.Marshal(struct {
		CaseID      pgtype.UUID         `json:"case_id"`
		Observation *observationCommand `json:"observation"`
	}{CaseID: id, Observation: observation})
	if err != nil {
		return witnessReceipt{}, err
	}
	keyDigest := s.digest("case-follow-up-http-key-v1", []byte(operation+"\x00"+key))
	digest := s.digest("case-follow-up-http-command-v1", payload)
	replay, err := q.FindCaseFollowUpRequest(ctx, sqlc.FindCaseFollowUpRequestParams{
		AccountID: actor, Operation: operation, KeyDigest: keyDigest, At: at,
	})
	if err == nil {
		if replay.CaseID != id || !hmac.Equal(replay.CommandDigest, digest) {
			return witnessReceipt{}, keyReused
		}
		if observation == nil {
			return witnessReceipt{}, nil
		}
		row, err := q.ReadWitnessReceipt(ctx, sqlc.ReadWitnessReceiptParams{ID: replay.ObservationID, CaseID: id, AuthorID: actor})
		if errors.Is(err, pgx.ErrNoRows) {
			return witnessReceipt{}, notFound
		}
		return witnessReceipt{ID: row.ID, CaseID: row.CaseID, CreatedAt: row.CreatedAt.Time.UTC()}, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return witnessReceipt{}, err
	}

	var result witnessReceipt
	if observation != nil {
		result, err = s.insertObservation(ctx, q, id, actor, status, *observation, at)
		if err != nil {
			return witnessReceipt{}, err
		}
	}
	if err := q.EnsureCaseFollow(ctx, sqlc.EnsureCaseFollowParams{
		CaseID: id, UserID: actor, Source: source, CreatedAt: at,
	}); err != nil {
		return witnessReceipt{}, err
	}
	if err := q.DeleteExpiredCaseFollowUpKey(ctx, sqlc.DeleteExpiredCaseFollowUpKeyParams{
		AccountID: actor, Operation: operation, KeyDigest: keyDigest, At: at,
	}); err != nil {
		return witnessReceipt{}, err
	}
	err = q.RecordCaseFollowUp(ctx, sqlc.RecordCaseFollowUpParams{
		AccountID: actor, Operation: operation, KeyDigest: keyDigest, CommandDigest: digest,
		CaseID: id, ObservationID: result.ID, ExpiresAt: pgtype.Timestamptz{Time: at.Time.Add(caseRequestKeyTTL), Valid: true},
	})
	return result, err
}

func (s *service) insertObservation(
	ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID, status string,
	observation observationCommand, at pgtype.Timestamptz,
) (witnessReceipt, error) {
	if !s.cfg.ReportsEnabled {
		return witnessReceipt{}, readOnly
	}
	if status != "open" {
		return witnessReceipt{}, transitionNotAllowed
	}
	if observation.ObservedAt.After(at.Time.Add(5 * time.Minute)) {
		return witnessReceipt{}, invalidInput
	}
	event, err := q.InsertCasePatchedEvent(ctx, sqlc.InsertCasePatchedEventParams{
		CaseID: id, Type: "observations_added", ActorID: actor, CreatedAt: at,
	})
	if err != nil {
		return witnessReceipt{}, err
	}
	observationID, err := q.InsertWitnessObservation(ctx, sqlc.InsertWitnessObservationParams{
		CaseID: id, EventID: event, AuthorID: actor, Observations: observation.Observations,
		ObservedAt:  pgtype.Timestamptz{Time: observation.ObservedAt, Valid: true},
		PrivateNote: nullableText(observation.PrivateNote), CreatedAt: at,
	})
	return witnessReceipt{ID: observationID, CaseID: id, CreatedAt: at.Time.UTC()}, err
}
