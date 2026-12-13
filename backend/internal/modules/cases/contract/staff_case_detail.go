package contract

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// StaffCaseDetail is the audited projection. Contact data and media content require separate grants.
type StaffCaseDetail struct {
	ID                 value.ID             `json:"id"`
	RegionID           value.ID             `json:"region_id"`
	ReporterID         value.ID             `json:"reporter_id"`
	AnimalType         string               `json:"animal_type"`
	Situation          string               `json:"situation"`
	Observations       []string             `json:"observations"`
	Urgency            string               `json:"urgency"`
	Status             string               `json:"status"`
	Version            int64                `json:"version"`
	Visibility         string               `json:"visibility"`
	ModerationState    string               `json:"moderation_state"`
	DispatchGeneration int32                `json:"dispatch_generation"`
	ResponseState      string               `json:"response_state"`
	ObservedAt         time.Time            `json:"observed_at"`
	UpdatedAt          time.Time            `json:"updated_at"`
	ClosedAt           *time.Time           `json:"closed_at"`
	Outcome            *string              `json:"outcome"`
	OutcomeNote        *string              `json:"outcome_note"`
	CancelReason       *string              `json:"cancel_reason"`
	RelatedCaseID      value.ID             `json:"related_case_id"`
	DuplicateOfCaseID  value.ID             `json:"duplicate_of_case_id"`
	ApproximatePoint   *StaffPoint          `json:"approximate_point"`
	District           *string              `json:"district"`
	Location           *StaffLocation       `json:"location"`
	LocationUpdatedAt  *time.Time           `json:"location_updated_at"`
	PrivateLandmark    *string              `json:"private_landmark"`
	Description        *string              `json:"description"`
	ReporterIsNearby   bool                 `json:"reporter_is_nearby"`
	Assignment         *StaffCaseAssignment `json:"assignment"`
	Media              []StaffMediaState    `json:"media"`
	ReviewRequests     []StaffReviewRequest `json:"review_requests"`
}

type StaffPoint struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type StaffLocation struct {
	StaffPoint
	Source    string   `json:"source"`
	AccuracyM *float64 `json:"accuracy_m"`
}

type StaffCaseAssignment struct {
	ID                   value.ID  `json:"id"`
	ResponderID          value.ID  `json:"responder_id"`
	StartedAt            time.Time `json:"started_at"`
	ResponderDisplayName *string   `json:"responder_display_name"`
	OrganizationID       value.ID  `json:"organization_id"`
}

type StaffMediaState struct {
	ID              value.ID `json:"id"`
	ProcessingState string   `json:"processing_state"`
	ModerationState string   `json:"moderation_state"`
	Sensitivity     string   `json:"sensitivity"`
}

type StaffReviewRequest struct {
	ID        value.ID  `json:"id"`
	Type      string    `json:"type"`
	Reason    string    `json:"reason"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

type StaffHistoryEntry struct {
	ID          value.ID               `json:"id"`
	Type        string                 `json:"type"`
	CreatedAt   time.Time              `json:"created_at"`
	ActorLabel  *string                `json:"actor_label"`
	Outcome     *string                `json:"outcome"`
	Observation *StaffEventObservation `json:"observation"`
}

type StaffEventObservation struct {
	Observations []string  `json:"observations"`
	ObservedAt   time.Time `json:"observed_at"`
	PrivateNote  *string   `json:"private_note"`
}
