package model

import (
	"encoding/json"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// PublicCase is the closed public wire projection. Keep it independent of the participant DTO.
type PublicCase struct {
	ID               value.ID   `json:"id"`
	AnimalType       string     `json:"animal_type"`
	Situation        string     `json:"situation"`
	Status           string     `json:"status"`
	ObservedAt       time.Time  `json:"observed_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	ApproximatePoint *geo.Point `json:"approximate_point"`
	District         *string    `json:"district"`
}

type EligibleCase struct {
	PublicCase
	Observations         []string        `json:"observations"`
	Urgency              string          `json:"urgency"`
	Version              int64           `json:"version"`
	ApproximateDistanceM *int32          `json:"approximate_distance_m"`
	MediaPlaceholders    json.RawMessage `json:"media_placeholders"`
}
