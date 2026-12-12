// Package query projects authorized rows into separate audience-specific read models.
package query

import (
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/jackc/pgx/v5/pgtype"
)

// PublicCase is the closed public wire projection. Keep it independent of the participant DTO.
type PublicCase struct {
	ID               pgtype.UUID `json:"id"`
	AnimalType       string      `json:"animal_type"`
	Situation        string      `json:"situation"`
	Status           string      `json:"status"`
	ObservedAt       time.Time   `json:"observed_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
	ApproximatePoint *geo.Point  `json:"approximate_point"`
	District         *string     `json:"district"`
}

func NewPublicCase(id pgtype.UUID, animalType, situation, status string, observedAt, updatedAt pgtype.Timestamptz, hasPosition bool, lon, lat float64, district pgtype.Text) PublicCase {
	item := PublicCase{
		ID: id, AnimalType: animalType, Situation: situation, Status: status,
		ObservedAt: observedAt.Time.UTC(), UpdatedAt: updatedAt.Time.UTC(), District: textPointer(district),
	}
	if hasPosition {
		item.ApproximatePoint = &geo.Point{Lat: lat, Lon: lon}
	}
	return item
}

type EligibleCase struct {
	PublicCase
	Observations         []string        `json:"observations"`
	Urgency              string          `json:"urgency"`
	Version              int64           `json:"version"`
	ApproximateDistanceM *int32          `json:"approximate_distance_m"`
	MediaPlaceholders    json.RawMessage `json:"media_placeholders"`
}

func ProjectEligible(row sqlc.ReadEligibleResponderCasesRow) EligibleCase {
	result := EligibleCase{
		PublicCase: NewPublicCase(row.ID, row.AnimalType, row.Situation, row.Status, row.ObservedAt,
			row.UpdatedAt, row.HasPublicPosition, row.PublicLon, row.PublicLat, row.PublicArea),
		Observations: row.Observations, Urgency: row.Urgency, Version: row.Version,
		MediaPlaceholders: row.MediaPlaceholders,
	}
	if row.HasPublicPosition {
		result.ApproximateDistanceM = &row.PublicDistanceM
	}
	return result
}
