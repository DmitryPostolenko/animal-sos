package cases

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func ownCaseView(ctx context.Context, queries *sqlc.Queries, id, author pgtype.UUID) (participantCase, error) {
	row, err := queries.ReadOwnCase(ctx, sqlc.ReadOwnCaseParams{ID: id, AuthorID: author})
	if errors.Is(err, pgx.ErrNoRows) {
		return participantCase{}, notFound
	}
	if err != nil {
		return participantCase{}, err
	}
	if row.RelatedCaseID.Valid {
		row.RelatedCaseID, err = queries.FindVisibleRelatedCase(ctx, sqlc.FindVisibleRelatedCaseParams{ID: row.RelatedCaseID, AuthorID: author})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return participantCase{}, err
		}
	}
	result := participantCase{
		ID: row.ID, RegionID: row.RegionID, ReporterID: row.AuthorID, Version: row.Version,
		AnimalType: row.AnimalType, Situation: row.Situation, Status: row.Status,
		ObservedAt: row.ObservedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		District: textPointer(row.PublicArea), Observations: row.Observations, Urgency: row.Urgency,
		ResponseState: "not_evaluated", LocationUpdatedAt: timePointer(row.LocationUpdatedAt),
		PrivateLandmark: textPointer(row.PrivateLandmark), Description: textPointer(row.Description),
		ReporterIsNearby: row.ReporterIsNearby, RelatedCaseID: row.RelatedCaseID,
		ClosedAt: timePointer(row.ClosedAt), Outcome: textPointer(row.Outcome),
		OutcomeNote: textPointer(row.OutcomeNote), CancelReason: textPointer(row.CancelReason),
		Media: []caseMediaState{},
	}
	if row.ClosedAt.Valid {
		result.ResponseState = "closed"
	}
	result.Location = &exactLocation{Point: geo.Point{Lat: row.Lat, Lon: row.Lon}, Source: row.Source}
	if row.AccuracyM.Valid {
		result.Location.AccuracyM = &row.AccuracyM.Float64
	}
	if row.HasPublicPosition {
		result.ApproximatePoint = &geo.Point{Lat: row.PublicLat, Lon: row.PublicLon}
	}
	return result, nil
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
