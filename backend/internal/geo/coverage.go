package geo

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ErrOutsideCoverage applies equally to missing, disabled and uncovered regions.
var ErrOutsideCoverage = contract.ErrOutsideCoverage

// ResolveRegion finds enabled coverage. A caller publishing a case must pass
// its transaction so the region lock is held until the publication commits.
func ResolveRegion(ctx context.Context, db sqlc.DBTX, point Point, regionID pgtype.UUID) (pgtype.UUID, error) {
	if !point.Valid() {
		return pgtype.UUID{}, ErrOutsideCoverage
	}
	id, err := sqlc.New(db).ResolveEnabledRegion(ctx, sqlc.ResolveEnabledRegionParams{
		RegionID: regionID, Lat: point.Lat, Lon: point.Lon,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, ErrOutsideCoverage
	}
	return id, err
}

// WithinRegionRadius tests two authorized points in the same enabled region.
// The SQL uses geography for meter distances and applies the regional cap.
func WithinRegionRadius(ctx context.Context, db sqlc.DBTX, regionID pgtype.UUID, center, candidate Point, radiusM int) (bool, error) {
	if !center.Valid() || !candidate.Valid() || radiusM < 1000 || radiusM > 50000 {
		return false, nil
	}
	return sqlc.New(db).IsWithinRegionRadius(ctx, sqlc.IsWithinRegionRadiusParams{
		RegionID: regionID, RadiusM: int32(radiusM),
		CenterLat: center.Lat, CenterLon: center.Lon, CandidateLat: candidate.Lat, CandidateLon: candidate.Lon,
	})
}

// ProjectPublicPoint returns a grid point suitable for the public projection.
// Sensitive cases and points whose snapped position leaves coverage have no pin.
func ProjectPublicPoint(ctx context.Context, db sqlc.DBTX, regionID pgtype.UUID, point Point, sensitive bool) (*Point, error) {
	if sensitive || !point.Valid() {
		return nil, nil
	}
	result, err := sqlc.New(db).ProjectRegionalPublicPoint(ctx, sqlc.ProjectRegionalPublicPointParams{
		RegionID: regionID, Lat: point.Lat, Lon: point.Lon,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Point{Lat: result.Lat, Lon: result.Lon}, nil
}
