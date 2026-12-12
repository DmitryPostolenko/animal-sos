package cases

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	versionRequired       = &caseProblem{status: http.StatusPreconditionRequired, code: "VERSION_REQUIRED"}
	versionConflict       = &caseProblem{status: http.StatusConflict, code: "VERSION_CONFLICT"}
	transitionNotAllowed  = &caseProblem{status: http.StatusConflict, code: "TRANSITION_NOT_ALLOWED"}
	reassignmentRequired  = &caseProblem{status: http.StatusConflict, code: "CASE_REASSIGNMENT_REQUIRED"}
	caseAssignmentChanged = &caseProblem{status: http.StatusConflict, code: "CASE_ASSIGNMENT_CHANGED"}
)

func (s *service) update(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	raw, key, ok := readCaseCommand(c)
	if !id.Valid || !ok {
		writeCaseProblem(c, invalidInput)
		return
	}
	patch, ok := parseCasePatch(raw)
	if !ok {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.patchCase(c.Request.WithContext(ctx), id, patch, key)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *service) patchCase(request *http.Request, id pgtype.UUID, patch casePatch, key string) (query.ParticipantCase, error) {
	ctx := request.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '1500ms'"); err != nil {
		return query.ParticipantCase{}, err
	}
	queries := sqlc.New(tx)
	author, err := s.auth.ActiveAccountInTx(request, queries)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	current, err := queries.LockReporterCaseForUpdate(ctx, sqlc.LockReporterCaseForUpdateParams{ID: id, AuthorID: author})
	if errors.Is(err, pgx.ErrNoRows) {
		return query.ParticipantCase{}, notFound
	}
	if err != nil {
		return query.ParticipantCase{}, err
	}
	version, err := casePatchVersion(request.Header.Values("If-Match"))
	if err != nil {
		return query.ParticipantCase{}, err
	}
	at, err := queries.CasePublicationClock(ctx)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	payload, err := json.Marshal(struct {
		CaseID  pgtype.UUID `json:"case_id"`
		Version int64       `json:"version"`
		Patch   casePatch   `json:"patch"`
	}{CaseID: id, Version: version, Patch: patch})
	if err != nil {
		return query.ParticipantCase{}, err
	}
	keyDigest := s.digest("case-update-http-key-v1", []byte(key))
	commandDigest := s.digest("case-update-http-command-v1", payload)
	replay, err := queries.FindCaseUpdateRequest(ctx, sqlc.FindCaseUpdateRequestParams{
		AccountID: author, KeyDigest: keyDigest, At: at,
	})
	switch {
	case err == nil:
		if replay.CaseID != id || !hmac.Equal(replay.CommandDigest, commandDigest) {
			return query.ParticipantCase{}, keyReused
		}
	case errors.Is(err, pgx.ErrNoRows):
		if err := s.checkNewCasePatch(current, version, patch, at.Time); err != nil {
			return query.ParticipantCase{}, err
		}
		if err := applyCasePatch(ctx, tx, queries, id, author, current, patch, at); err != nil {
			return query.ParticipantCase{}, err
		}
		if err := queries.DeleteExpiredCaseUpdateKey(ctx, sqlc.DeleteExpiredCaseUpdateKeyParams{
			AccountID: author, KeyDigest: keyDigest, At: at,
		}); err != nil {
			return query.ParticipantCase{}, err
		}
		if err := queries.RecordCaseUpdate(ctx, sqlc.RecordCaseUpdateParams{
			AccountID: author, KeyDigest: keyDigest, CommandDigest: commandDigest, CaseID: id,
			ExpiresAt: pgtype.Timestamptz{Time: at.Time.Add(caseRequestKeyTTL), Valid: true},
		}); err != nil {
			return query.ParticipantCase{}, err
		}
	default:
		return query.ParticipantCase{}, err
	}

	result, err := ownCaseView(ctx, queries, id, author)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return query.ParticipantCase{}, err
	}
	return result, nil
}

func (s *service) checkNewCasePatch(current sqlc.LockReporterCaseForUpdateRow, version int64, patch casePatch, now time.Time) error {
	if version != current.Version {
		return versionConflict
	}
	if !s.cfg.ReportsEnabled {
		return readOnly
	}
	switch current.Status {
	case "open", "accepted", "in_progress":
	default:
		return transitionNotAllowed
	}
	if version == MaxVersion {
		return transitionNotAllowed
	}
	if current.Status != "open" {
		return nil
	}
	if patch.ContactSharing != nil && patch.ContactSharing.ShareWithAssignee {
		return caseAssignmentChanged
	}
	if patch.ObservedAt != nil && patch.ObservedAt.After(now.Add(5*time.Minute)) {
		return invalidInput
	}
	return nil
}

func applyCasePatch(
	ctx context.Context, tx pgx.Tx, queries *sqlc.Queries, id, author pgtype.UUID,
	current sqlc.LockReporterCaseForUpdateRow, patch casePatch, at pgtype.Timestamptz,
) error {
	contact := patch.ContactSharing
	var assignment sqlc.LockCasePatchAssignmentRow
	if current.Status != "open" {
		var err error
		assignment, err = queries.LockCasePatchAssignment(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return reassignmentRequired
		}
		if err != nil {
			return err
		}
		if patch.AnimalType != nil || patch.Situation != nil || patch.Urgency != nil || patch.ObservedAt != nil {
			return invalidInput
		}
		if contact != nil && contact.ShareWithAssignee && contact.AssignmentID != assignment.ID {
			return caseAssignmentChanged
		}
	}

	update := sqlc.ApplyCasePatchParams{
		ID: id, AnimalType: current.AnimalType, Situation: current.Situation,
		Observations: current.Observations, Urgency: current.Urgency, ObservedAt: current.ObservedAt,
		Visibility: current.Visibility, UpdatedAt: at,
	}
	if patch.AnimalType != nil {
		update.AnimalType = *patch.AnimalType
	}
	if patch.Situation != nil {
		update.Situation = *patch.Situation
	}
	if patch.Observations != nil {
		update.Observations = *patch.Observations
	}
	if patch.Urgency != nil {
		update.Urgency = *patch.Urgency
	}
	if patch.ObservedAt != nil {
		update.ObservedAt = pgtype.Timestamptz{Time: patch.ObservedAt.Truncate(time.Microsecond), Valid: true}
	}
	// A reporter's edit may make a case more private. Only moderation can relist it.
	if update.Situation == "suspected_cruelty" && update.Visibility == "listed" {
		update.Visibility = "restricted"
	}
	classificationChanged := update.AnimalType != current.AnimalType ||
		update.Situation != current.Situation || update.Visibility != current.Visibility
	moved, err := applyCaseLocationPatch(ctx, tx, queries, current.RegionID, update, patch, classificationChanged)
	if err != nil {
		return err
	}
	update.Reevaluate = moved || classificationChanged || update.Urgency != current.Urgency ||
		!update.ObservedAt.Time.Equal(current.ObservedAt.Time) || !slices.Equal(update.Observations, current.Observations)
	if err := queries.ApplyCasePatch(ctx, update); err != nil {
		return err
	}
	if assignment.ID.Valid {
		// Match the resulting case without locking the responder profile. Staff
		// review locks that profile before taking the case lock and rechecks it.
		matches, err := queries.CasePatchAssignmentMatches(ctx, sqlc.CasePatchAssignmentMatchesParams{
			CaseID: id, ResponderID: assignment.ResponderID,
		})
		if err != nil {
			return err
		}
		if !matches {
			return reassignmentRequired
		}
		if contact != nil {
			if err := queries.SetCasePatchPhoneSharing(ctx, sqlc.SetCasePatchPhoneSharingParams{
				ID: assignment.ID, ShareReporterPhone: contact.ShareWithAssignee,
			}); err != nil {
				return err
			}
		}
	}
	if err := applyCasePrivatePatch(ctx, queries, id, patch); err != nil {
		return err
	}
	eventType := "case_updated"
	if moved {
		eventType = "location_updated"
	}
	event, err := queries.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: id, ActorID: author, Type: eventType, At: at,
		AssignmentID: assignment.ID, Visibility: "participant",
	})
	if err != nil || !update.Reevaluate {
		return err
	}
	if moved && assignment.ID.Valid {
		return queries.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{
			EventID: event, Kind: "case_location_changed", At: at,
		})
	}
	return queries.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
}

func applyCaseLocationPatch(
	ctx context.Context, tx pgx.Tx, queries *sqlc.Queries, regionID pgtype.UUID,
	update sqlc.ApplyCasePatchParams, patch casePatch, classificationChanged bool,
) (bool, error) {
	if patch.Location == nil && patch.PrivateLandmark == nil && !classificationChanged {
		return false, nil
	}
	location := sqlc.ApplyCaseLocationPatchParams{CaseID: update.ID, UpdatedAt: update.UpdatedAt}
	moved := false
	if patch.Location != nil || classificationChanged {
		old, err := queries.ReadCasePatchPoint(ctx, update.ID)
		if err != nil {
			return false, err
		}
		point := geo.Point{Lat: old.Lat, Lon: old.Lon}
		if patch.Location != nil {
			moved = point != patch.Location.Point
			point = patch.Location.Point
			if _, err := geo.ResolveRegion(ctx, tx, point, regionID); err != nil {
				if errors.Is(err, geo.ErrOutsideCoverage) {
					return false, outsideCoverage
				}
				return false, err
			}
			location.SetLocation = true
			location.Lat, location.Lon = point.Lat, point.Lon
			location.Source = patch.Location.Source
			if accuracy := patch.Location.AccuracyM; accuracy != nil {
				location.AccuracyM = pgtype.Float8{Float64: *accuracy, Valid: true}
			}
		}
		sensitive := omitsPublicPoint(update.Visibility, update.AnimalType)
		projected, err := geo.ProjectPublicPoint(ctx, tx, regionID, point, sensitive)
		if err != nil {
			return false, err
		}
		location.Reproject = true
		location.ClearPublicArea = moved || sensitive
		if projected != nil {
			location.PublicLat = pgtype.Float8{Float64: projected.Lat, Valid: true}
			location.PublicLon = pgtype.Float8{Float64: projected.Lon, Valid: true}
		}
	}
	if patch.PrivateLandmark != nil {
		location.SetLandmark = true
		location.PrivateLandmark = nullableText(patch.PrivateLandmark.Value)
	}
	return moved, queries.ApplyCaseLocationPatch(ctx, location)
}

func applyCasePrivatePatch(ctx context.Context, queries *sqlc.Queries, id pgtype.UUID, patch casePatch) error {
	if patch.Description == nil && patch.ReporterIsNearby == nil && patch.ContactSharing == nil {
		return nil
	}
	details := sqlc.ApplyCasePrivatePatchParams{CaseID: id}
	if patch.Description != nil {
		details.SetDescription = true
		details.Description = nullableText(patch.Description.Value)
	}
	if patch.ReporterIsNearby != nil {
		details.ReporterIsNearby = pgtype.Bool{Bool: *patch.ReporterIsNearby, Valid: true}
	}
	if patch.ContactSharing != nil {
		details.SetPhone = true
		details.ReporterPhone = nullableText(patch.ContactSharing.Phone)
	}
	return queries.ApplyCasePrivatePatch(ctx, details)
}
