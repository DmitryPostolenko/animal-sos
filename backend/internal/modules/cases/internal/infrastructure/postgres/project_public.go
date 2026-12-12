package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func NewPublicCase(id pgtype.UUID, animalType, situation, status string, observedAt, updatedAt pgtype.Timestamptz, hasPosition bool, lon, lat float64, district pgtype.Text) model.PublicCase {
	item := model.PublicCase{
		ID: value.ID(id), AnimalType: animalType, Situation: situation, Status: status,
		ObservedAt: observedAt.Time.UTC(), UpdatedAt: updatedAt.Time.UTC(), District: textPointer(district),
	}
	if hasPosition {
		item.ApproximatePoint = &geo.Point{Lat: lat, Lon: lon}
	}
	return item
}

func ProjectEligible(row sqlc.ReadEligibleResponderCasesRow) model.EligibleCase {
	result := model.EligibleCase{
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
