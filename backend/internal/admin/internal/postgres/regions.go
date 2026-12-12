package postgres

import (
	"context"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const staffRegionColumns = `
	id, name, ST_AsGeoJSON(polygon, 17, 0), enabled, timezone, operator_hours, locale,
	coalesce((policy_config->>'public_grid_m')::integer, 500),
	coalesce((policy_config->>'responder_radius_max_m')::integer, 50000)`

func RegionPage(ctx context.Context, tx pgx.Tx, globalScope bool, regions []pgtype.UUID, after pgtype.UUID, limit int) (pgx.Rows, error) {
	return tx.Query(ctx, `
		SELECT `+staffRegionColumns+` FROM public.service_regions
		WHERE ($1::boolean OR id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR id > $3)
		ORDER BY id LIMIT $4`, globalScope, regions, after, limit)
}

func LockRegion(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
					SELECT `+staffRegionColumns+` FROM public.service_regions WHERE id = $1 FOR UPDATE`, id)
}

func Region(ctx context.Context, tx pgx.Tx, replayID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
						SELECT `+staffRegionColumns+` FROM public.service_regions WHERE id = $1`, replayID)
}

func ValidateGeometry(ctx context.Context, tx pgx.Tx, geometry string) pgx.Row {
	return tx.QueryRow(ctx, "SELECT ST_IsValid(ST_GeomFromGeoJSON($1::text), 0)", geometry)
}

type CreateRegionParams struct {
	Name                *string
	Geometry            *string
	Enabled             *bool
	Timezone            *string
	OperatorHours       *geo.Hours
	Locale              *string
	PublicGridM         *int
	ResponderRadiusMaxM *int
}

func CreateRegion(ctx context.Context, tx pgx.Tx, p CreateRegionParams) pgx.Row {
	return tx.QueryRow(ctx, `
			INSERT INTO public.service_regions (name, polygon, enabled, timezone, operator_hours, locale, policy_config)
			VALUES ($1, ST_GeomFromGeoJSON($2::text), $3, $4, $5, $6,
				jsonb_build_object('public_grid_m', $7::integer, 'responder_radius_max_m', $8::integer))
			RETURNING `+staffRegionColumns, p.Name, p.Geometry, p.Enabled, p.Timezone, p.OperatorHours, p.Locale, p.PublicGridM, p.ResponderRadiusMaxM)
}

type UpdateRegionParams struct {
	ID                  pgtype.UUID
	Name                *string
	Geometry            *string
	Enabled             *bool
	Timezone            *string
	OperatorHours       *geo.Hours
	Locale              *string
	PublicGridM         *int
	ResponderRadiusMaxM *int
}

func UpdateRegion(ctx context.Context, tx pgx.Tx, p UpdateRegionParams) pgx.Row {
	return tx.QueryRow(ctx, `
		UPDATE public.service_regions
		SET name = coalesce($2, name), polygon = coalesce(ST_GeomFromGeoJSON($3::text), polygon),
			enabled = coalesce($4, enabled), timezone = coalesce($5, timezone),
			operator_hours = coalesce($6, operator_hours), locale = coalesce($7, locale),
			policy_config = policy_config || jsonb_strip_nulls(
				jsonb_build_object('public_grid_m', $8::integer, 'responder_radius_max_m', $9::integer))
		WHERE id = $1 RETURNING `+staffRegionColumns, p.ID, p.Name, p.Geometry, p.Enabled, p.Timezone, p.OperatorHours, p.Locale, p.PublicGridM, p.ResponderRadiusMaxM)
}
