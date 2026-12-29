package postgres

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/model"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func ProjectParticipant(row sqlc.ReadOwnCasePageRow) model.ParticipantCase {
	result := model.ParticipantCase{
		ID: value.ID(row.ID), RegionID: value.ID(row.RegionID), ReporterID: value.ID(row.AuthorID), Version: row.Version,
		AnimalType: row.AnimalType, Situation: row.Situation, Status: row.Status,
		ObservedAt: row.ObservedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		District: textPointer(row.PublicArea), Observations: row.Observations, Urgency: row.Urgency,
		CoordinationReview: row.CoordinationReview,
		ResponseState:      row.ResponseState, LocationUpdatedAt: timePointer(row.LocationUpdatedAt),
		PrivateLandmark: textPointer(row.PrivateLandmark), Description: textPointer(row.Description),
		ReporterIsNearby: row.ReporterIsNearby, RelatedCaseID: value.ID(row.VisibleRelatedCaseID), DuplicateOfCaseID: value.ID(row.VisibleDuplicateOfID),
		ClosedAt: timePointer(row.ClosedAt), Outcome: textPointer(row.Outcome),
		OutcomeNote: textPointer(row.OutcomeNote), CancelReason: textPointer(row.CancelReason),
		Media: row.ParticipantMedia,
	}
	if row.ReporterPhone != "" {
		result.ReporterPhone = &row.ReporterPhone
	}
	if row.AssignmentID.Valid {
		result.Assignment = &model.Assignment{
			ID: value.ID(row.AssignmentID), ResponderID: value.ID(row.ResponderID),
			ResponderDisplayName: textPointer(row.ResponderDisplayName), StartedAt: row.AssignedAt.Time.UTC(),
		}
		result.ResponseState = "assigned"
	}
	if row.ClosedAt.Valid {
		result.ResponseState = "closed"
	}
	result.Location = &model.Location{Point: geo.Point{Lat: row.Lat, Lon: row.Lon}, Source: row.Source}
	if row.AccuracyM.Valid {
		result.Location.AccuracyM = &row.AccuracyM.Float64
	}
	if row.HasPublicPosition {
		result.ApproximatePoint = &geo.Point{Lat: row.PublicLat, Lon: row.PublicLon}
	}
	return result
}

func textPointer(text pgtype.Text) *string {
	if !text.Valid {
		return nil
	}
	return &text.String
}

func timePointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	stamp := value.Time.UTC()
	return &stamp
}
