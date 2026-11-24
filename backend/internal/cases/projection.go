package cases

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/jackc/pgx/v5/pgtype"
)

type exactLocation struct {
	geo.Point
	Source    string   `json:"source"`
	AccuracyM *float64 `json:"accuracy_m"`
}

// participantCase is the private wire projection returned to an authorized participant.
type participantCase struct {
	ID                pgtype.UUID      `json:"id"`
	AnimalType        string           `json:"animal_type"`
	Situation         string           `json:"situation"`
	Status            string           `json:"status"`
	ObservedAt        time.Time        `json:"observed_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	ApproximatePoint  *geo.Point       `json:"approximate_point"`
	District          *string          `json:"district"`
	Version           int64            `json:"version"`
	RegionID          pgtype.UUID      `json:"region_id"`
	Observations      []string         `json:"observations"`
	Urgency           string           `json:"urgency"`
	ResponseState     string           `json:"response_state"`
	Location          *exactLocation   `json:"location"`
	LocationUpdatedAt *time.Time       `json:"location_updated_at"`
	PrivateLandmark   *string          `json:"private_landmark"`
	Description       *string          `json:"description"`
	ReporterIsNearby  bool             `json:"reporter_is_nearby"`
	Assignment        *caseAssignment  `json:"assignment"`
	Media             []caseMediaState `json:"media"`
	ClosedAt          *time.Time       `json:"closed_at"`
	Outcome           *string          `json:"outcome"`
	OutcomeNote       *string          `json:"outcome_note"`
	CancelReason      *string          `json:"cancel_reason"`
	RelatedCaseID     pgtype.UUID      `json:"related_case_id"`
	DuplicateOfCaseID pgtype.UUID      `json:"duplicate_of_case_id"`
	ReporterPhone     *string          `json:"reporter_phone"`
	ReporterID        pgtype.UUID      `json:"reporter_id"`
}

type caseAssignment struct {
	ID                   pgtype.UUID `json:"id"`
	ResponderID          pgtype.UUID `json:"responder_id"`
	ResponderDisplayName *string     `json:"responder_display_name"`
	OrganizationID       pgtype.UUID `json:"organization_id"`
	StartedAt            time.Time   `json:"started_at"`
}

type caseMediaState struct {
	ID              pgtype.UUID `json:"id"`
	ProcessingState string      `json:"processing_state"`
	ModerationState string      `json:"moderation_state"`
	Sensitivity     string      `json:"sensitivity"`
}

func omitsPublicPoint(visibility, animalType string) bool {
	return visibility != "listed" || animalType == "bird" || animalType == "wild_mammal" || animalType == "reptile"
}
