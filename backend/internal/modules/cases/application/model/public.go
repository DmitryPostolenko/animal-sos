package model

import (
	"encoding/json"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// PublicCase is the closed public read projection, independent of the participant model.
type PublicCase struct {
	ID               value.ID
	AnimalType       string
	Situation        string
	Status           string
	ObservedAt       time.Time
	UpdatedAt        time.Time
	ApproximatePoint *geo.Point
	District         *string
}

type EligibleCase struct {
	PublicCase
	Observations         []string
	Urgency              string
	Version              int64
	ApproximateDistanceM *int32
	MediaPlaceholders    json.RawMessage
}
