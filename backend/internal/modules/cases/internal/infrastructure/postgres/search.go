package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Search struct{ q *sqlc.Queries }

func NewSearch(pool *pgxpool.Pool) Search { return Search{sqlc.New(pool)} }

func Snapshot(pool *pgxpool.Pool) application.Work[query.SearchReader] {
	return func(ctx context.Context, run func(context.Context, query.SearchReader) error) error {
		return pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error { return run(ctx, Search{sqlc.New(tx)}) })
	}
}

func (s Search) Recent(ctx context.Context, f query.Filter, after query.SearchPosition, limit int) ([]query.Match, error) {
	rows, err := s.q.ListRecentPublicCases(ctx, sqlc.ListRecentPublicCasesParams{
		RegionID: pgtype.UUID(f.RegionID), AnimalType: f.AnimalType, Situation: f.Situation, Status: f.Status,
		AfterID: pgtype.UUID(after.ID), AfterUpdatedAt: optionalStamp(after.UpdatedAt), PageSize: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]query.Match, len(rows))
	for i, r := range rows {
		out[i].PublicCase = NewPublicCase(r.ID, r.AnimalType, r.Situation, r.Status, r.ObservedAt, r.UpdatedAt, r.HasPublicPosition, r.Lon, r.Lat, r.PublicArea)
	}
	return out, nil
}

func (s Search) Spatial(ctx context.Context, f query.Filter, limit int) ([]query.Match, error) {
	params := sqlc.ListSpatialPublicCasesParams{
		RegionID: pgtype.UUID(f.RegionID), AnimalType: f.AnimalType, Situation: f.Situation, Status: f.Status,
		CenterLon: f.Center.Lon, CenterLat: f.Center.Lat, RadiusM: f.RadiusM, CandidateLimit: int32(limit),
		East: 1, North: 1, // Valid placeholder envelope for a radius search.
	}
	if f.BBox != nil {
		params.West, params.South, params.East, params.North = f.BBox[0], f.BBox[1], f.BBox[2], f.BBox[3]
	}
	rows, err := s.q.ListSpatialPublicCases(ctx, params)
	if err != nil {
		return nil, err
	}
	out := make([]query.Match, len(rows))
	for i, r := range rows {
		out[i] = query.Match{PublicCase: NewPublicCase(r.ID, r.AnimalType, r.Situation, r.Status, r.ObservedAt, r.UpdatedAt, true, r.Lon, r.Lat, r.PublicArea), RadiusCap: r.RadiusCap, DistanceM: r.DistanceM}
	}
	return out, nil
}

func (s Search) RadiusCap(ctx context.Context, f query.Filter) (int32, error) {
	return s.q.PublicSearchRadiusCap(ctx, sqlc.PublicSearchRadiusCapParams{RegionID: pgtype.UUID(f.RegionID), CenterLon: f.Center.Lon, CenterLat: f.Center.Lat})
}

func (s Store) Duplicates(ctx context.Context, f query.DuplicateFilter, after query.Distance, limit int) ([]query.Match, error) {
	rows, err := s.q.ListPossibleDuplicateCases(ctx, sqlc.ListPossibleDuplicateCasesParams{
		AnimalType: f.AnimalType, CenterLon: f.Center.Lon, CenterLat: f.Center.Lat, AfterID: pgtype.UUID(after.ID), AfterDistanceM: after.DistanceM, PageSize: int32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]query.Match, len(rows))
	for i, r := range rows {
		out[i] = query.Match{PublicCase: NewPublicCase(r.ID, r.AnimalType, r.Situation, r.Status, r.ObservedAt, r.UpdatedAt, true, r.Lon, r.Lat, r.PublicArea), DistanceM: r.DistanceM}
	}
	return out, nil
}
