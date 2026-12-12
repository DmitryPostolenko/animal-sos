package model

import (
	"encoding/json"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Location struct {
	geo.Point
	Source    string   `json:"source"`
	AccuracyM *float64 `json:"accuracy_m"`
}

// ParticipantCase is the private wire projection returned to an authorized participant.
type ParticipantCase struct {
	ID                value.ID        `json:"id"`
	AnimalType        string          `json:"animal_type"`
	Situation         string          `json:"situation"`
	Status            string          `json:"status"`
	ObservedAt        time.Time       `json:"observed_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	ApproximatePoint  *geo.Point      `json:"approximate_point"`
	District          *string         `json:"district"`
	Version           int64           `json:"version"`
	RegionID          value.ID        `json:"region_id"`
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
	RelatedCaseID     value.ID        `json:"related_case_id"`
	DuplicateOfCaseID value.ID        `json:"duplicate_of_case_id"`
	ReporterPhone     *string         `json:"reporter_phone"`
	ReporterID        value.ID        `json:"reporter_id"`
}

type Assignment struct {
	ID                   value.ID  `json:"id"`
	ResponderID          value.ID  `json:"responder_id"`
	ResponderDisplayName *string   `json:"responder_display_name"`
	OrganizationID       value.ID  `json:"organization_id"`
	StartedAt            time.Time `json:"started_at"`
}
