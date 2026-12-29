package model

import (
	"encoding/json"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Location struct {
	geo.Point
	Source    string
	AccuracyM *float64
}

// ParticipantCase is the private read projection returned to an authorized participant.
type ParticipantCase struct {
	ID                 value.ID
	AnimalType         string
	Situation          string
	Status             string
	ObservedAt         time.Time
	UpdatedAt          time.Time
	ApproximatePoint   *geo.Point
	District           *string
	Version            int64
	RegionID           value.ID
	Observations       []string
	Urgency            string
	ResponseState      string
	CoordinationReview string
	Location           *Location
	LocationUpdatedAt  *time.Time
	PrivateLandmark    *string
	Description        *string
	ReporterIsNearby   bool
	Assignment         *Assignment
	Media              json.RawMessage
	ClosedAt           *time.Time
	Outcome            *string
	OutcomeNote        *string
	CancelReason       *string
	RelatedCaseID      value.ID
	DuplicateOfCaseID  value.ID
	ReporterPhone      *string
	ReporterID         value.ID
}

type Assignment struct {
	ID                   value.ID
	ResponderID          value.ID
	ResponderDisplayName *string
	OrganizationID       value.ID
	StartedAt            time.Time
}
