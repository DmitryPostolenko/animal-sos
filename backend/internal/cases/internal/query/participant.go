package query

import (
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/jackc/pgx/v5/pgtype"
)

type Location struct {
	geo.Point
	Source    string   `json:"source"`
	AccuracyM *float64 `json:"accuracy_m"`
}

// ParticipantCase is the private wire projection returned to an authorized participant.
type ParticipantCase struct {
	ID                pgtype.UUID     `json:"id"`
	AnimalType        string          `json:"animal_type"`
	Situation         string          `json:"situation"`
	Status            string          `json:"status"`
	ObservedAt        time.Time       `json:"observed_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	ApproximatePoint  *geo.Point      `json:"approximate_point"`
	District          *string         `json:"district"`
	Version           int64           `json:"version"`
	RegionID          pgtype.UUID     `json:"region_id"`
	Observations      []string        `json:"observations"`
	Urgency           string          `json:"urgency"`
	ResponseState     string          `json:"response_state"`
	Location          *Location       `json:"location"`
	LocationUpdatedAt *time.Time      `json:"location_updated_at"`
	PrivateLandmark   *string         `json:"private_landmark"`
	Description       *string         `json:"description"`
	ReporterIsNearby  bool            `json:"reporter_is_nearby"`
	Assignment        *Assignment     `json:"assignment"`
	Media             json.RawMessage `json:"media"`
	ClosedAt          *time.Time      `json:"closed_at"`
	Outcome           *string         `json:"outcome"`
	OutcomeNote       *string         `json:"outcome_note"`
	CancelReason      *string         `json:"cancel_reason"`
	RelatedCaseID     pgtype.UUID     `json:"related_case_id"`
	DuplicateOfCaseID pgtype.UUID     `json:"duplicate_of_case_id"`
	ReporterPhone     *string         `json:"reporter_phone"`
	ReporterID        pgtype.UUID     `json:"reporter_id"`
}

type Assignment struct {
	ID                   pgtype.UUID `json:"id"`
	ResponderID          pgtype.UUID `json:"responder_id"`
	ResponderDisplayName *string     `json:"responder_display_name"`
	OrganizationID       pgtype.UUID `json:"organization_id"`
	StartedAt            time.Time   `json:"started_at"`
}

func ProjectParticipant(row sqlc.ReadOwnCasePageRow) ParticipantCase {
	result := ParticipantCase{
		ID: row.ID, RegionID: row.RegionID, ReporterID: row.AuthorID, Version: row.Version,
		AnimalType: row.AnimalType, Situation: row.Situation, Status: row.Status,
		ObservedAt: row.ObservedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		District: textPointer(row.PublicArea), Observations: row.Observations, Urgency: row.Urgency,
		ResponseState: row.ResponseState, LocationUpdatedAt: timePointer(row.LocationUpdatedAt),
		PrivateLandmark: textPointer(row.PrivateLandmark), Description: textPointer(row.Description),
		ReporterIsNearby: row.ReporterIsNearby, RelatedCaseID: row.VisibleRelatedCaseID, DuplicateOfCaseID: row.VisibleDuplicateOfID,
		ClosedAt: timePointer(row.ClosedAt), Outcome: textPointer(row.Outcome),
		OutcomeNote: textPointer(row.OutcomeNote), CancelReason: textPointer(row.CancelReason),
		Media: row.ParticipantMedia,
	}
	if row.ReporterPhone != "" {
		result.ReporterPhone = &row.ReporterPhone
	}
	if row.AssignmentID.Valid {
		result.Assignment = &Assignment{
			ID: row.AssignmentID, ResponderID: row.ResponderID,
			ResponderDisplayName: textPointer(row.ResponderDisplayName), StartedAt: row.AssignedAt.Time.UTC(),
		}
		result.ResponseState = "assigned"
	}
	if row.ClosedAt.Valid {
		result.ResponseState = "closed"
	}
	result.Location = &Location{Point: geo.Point{Lat: row.Lat, Lon: row.Lon}, Source: row.Source}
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
