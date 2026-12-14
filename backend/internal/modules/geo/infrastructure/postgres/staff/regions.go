package staff

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const staffRegionColumns = `
	id, name, ST_AsGeoJSON(polygon, 17, 0), enabled, timezone, operator_hours, locale,
	coalesce((policy_config->>'public_grid_m')::integer, 500),
	coalesce((policy_config->>'responder_radius_max_m')::integer, 50000)`

func (s Store) RegionPage(ctx context.Context, globalScope bool, regions []value.ID, after value.ID, limit int) ([]contract.StaffRegion, error) {
	rows, err := s.tx.Query(ctx, `
		SELECT `+staffRegionColumns+` FROM public.service_regions
		WHERE ($1::boolean OR id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR id > $3)
		ORDER BY id LIMIT $4`, globalScope, dbtx.UUIDs(regions), pgtype.UUID(after), limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]contract.StaffRegion{}, rows, scanRegionRow)
}

func (s Store) LockRegion(ctx context.Context, id value.ID) (contract.StaffRegion, error) {
	row := s.tx.QueryRow(ctx, `
					SELECT `+staffRegionColumns+` FROM public.service_regions WHERE id = $1 FOR UPDATE`, pgtype.UUID(id))
	return scanStaffRegion(row)
}

func (s Store) Region(ctx context.Context, replayID value.ID) (contract.StaffRegion, error) {
	row := s.tx.QueryRow(ctx, `
						SELECT `+staffRegionColumns+` FROM public.service_regions WHERE id = $1`, pgtype.UUID(replayID))
	return scanStaffRegion(row)
}

func (s Store) ValidateGeometry(ctx context.Context, geometry string) (bool, error) {
	row := s.tx.QueryRow(ctx, "SELECT ST_IsValid(ST_GeomFromGeoJSON($1::text), 0)", geometry)
	var out bool
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) CreateRegion(ctx context.Context, p command.RegionWrite) (contract.StaffRegion, error) {
	row := s.tx.QueryRow(ctx, `
			INSERT INTO public.service_regions (name, polygon, enabled, timezone, operator_hours, locale, policy_config)
			VALUES ($1, ST_GeomFromGeoJSON($2::text), $3, $4, $5, $6,
				jsonb_build_object('public_grid_m', $7::integer, 'responder_radius_max_m', $8::integer))
			RETURNING `+staffRegionColumns, p.Name, p.Geometry, p.Enabled, p.Timezone, p.OperatorHours, p.Locale, p.PublicGridM, p.ResponderRadiusMaxM)
	return scanStaffRegion(row)
}

func (s Store) UpdateRegion(ctx context.Context, p command.RegionWrite) (contract.StaffRegion, error) {
	row := s.tx.QueryRow(ctx, `
		UPDATE public.service_regions
		SET name = coalesce($2, name), polygon = coalesce(ST_GeomFromGeoJSON($3::text), polygon),
			enabled = coalesce($4, enabled), timezone = coalesce($5, timezone),
			operator_hours = coalesce($6, operator_hours), locale = coalesce($7, locale),
			policy_config = policy_config || jsonb_strip_nulls(
				jsonb_build_object('public_grid_m', $8::integer, 'responder_radius_max_m', $9::integer))
		WHERE id = $1 RETURNING `+staffRegionColumns, pgtype.UUID(p.ID), p.Name, p.Geometry, p.Enabled, p.Timezone, p.OperatorHours, p.Locale, p.PublicGridM, p.ResponderRadiusMaxM)
	return scanStaffRegion(row)
}

func scanStaffRegion(row pgx.Row) (contract.StaffRegion, error) {
	var region contract.StaffRegion
	var geometry []byte
	err := row.Scan((*pgtype.UUID)(&region.ID), &region.Name, &geometry, &region.Enabled, &region.Timezone, &region.OperatorHours,
		&region.Locale, &region.PublicGridM, &region.ResponderRadiusMaxM)
	if errors.Is(err, pgx.ErrNoRows) {
		return region, value.ErrMissing
	}
	if err != nil {
		return region, err
	}
	region.Polygon, err = contract.PolygonFromGeoJSON(geometry)
	return region, err
}

func scanRegionRow(row pgx.CollectableRow) (contract.StaffRegion, error) { return scanStaffRegion(row) }
