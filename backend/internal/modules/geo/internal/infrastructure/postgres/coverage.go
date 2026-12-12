package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Store struct{ q *sqlc.Queries }

func New(db sqlc.DBTX) Store { return Store{q: sqlc.New(db)} }

func (s Store) Resolve(ctx context.Context, p contract.Point, id value.ID) (value.ID, error) {
	region, err := s.q.ResolveEnabledRegion(ctx, sqlc.ResolveEnabledRegionParams{RegionID: pgtype.UUID(id), Lat: p.Lat, Lon: p.Lon})
	if errors.Is(err, pgx.ErrNoRows) {
		return value.ID{}, nil
	}
	return value.ID(region), err
}

func (s Store) Project(ctx context.Context, id value.ID, p contract.Point) (*contract.Point, error) {
	row, err := s.q.ProjectRegionalPublicPoint(ctx, sqlc.ProjectRegionalPublicPointParams{RegionID: pgtype.UUID(id), Lat: p.Lat, Lon: p.Lon})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &contract.Point{Lat: row.Lat, Lon: row.Lon}, nil
}

func (s Store) CoversArea(ctx context.Context, id value.ID, p contract.Point, radius int32) (bool, error) {
	_, err := s.q.ValidateResponderArea(ctx, sqlc.ValidateResponderAreaParams{RegionID: pgtype.UUID(id), RadiusM: radius, Lon: p.Lon, Lat: p.Lat})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s Store) WithinRadius(ctx context.Context, id value.ID, center, candidate contract.Point, radius int32) (bool, error) {
	return s.q.IsWithinRegionRadius(ctx, sqlc.IsWithinRegionRadiusParams{
		RegionID: pgtype.UUID(id), RadiusM: radius,
		CenterLat: center.Lat, CenterLon: center.Lon, CandidateLat: candidate.Lat, CandidateLon: candidate.Lon,
	})
}

func (s Store) Bounds(ctx context.Context, id value.ID) (*contract.Bounds, error) {
	row, err := s.q.GetEnabledRegionBounds(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b := contract.Bounds(row)
	return &b, nil
}

func (s Store) TakeSlot(ctx context.Context, account value.ID) (bool, error) {
	_, err := s.q.TakeGeocodingSlot(ctx, pgtype.UUID(account))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
