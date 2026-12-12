package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const responderSummaryColumns = `p.user_id, p.region_id, p.verification_status, p.requested_capabilities, p.updated_at`

const responderDetailColumns = responderSummaryColumns + `,
	p.display_name, p.organization_name,
	public.ST_Y(p.area_center::geometry), public.ST_X(p.area_center::geometry), p.radius_m,
	p.approved_capabilities, p.availability, p.requested_area_id,
	public.ST_Y(p.requested_area_center::geometry), public.ST_X(p.requested_area_center::geometry), p.requested_radius_m`

const scopedResponderProfile = `
	FROM public.responder_profiles p
	JOIN public.identity_accounts a ON a.id = p.user_id AND a.status = 'active'
	WHERE p.user_id = $1 AND ($2::boolean OR p.region_id = ANY($3::uuid[]))`

const scopedResponderApplication = scopedResponderProfile + ` AND p.verification_status <> 'not_applied'`

type ResponderPageParams struct {
	GlobalScope       bool
	Regions           []pgtype.UUID
	RegionID          pgtype.UUID
	Status            string
	AreaReviewPending *bool
	After             pgtype.UUID
	Limit             int
}

func ResponderPage(ctx context.Context, tx pgx.Tx, p ResponderPageParams) (pgx.Rows, error) {
	return tx.Query(ctx, `
		SELECT `+responderSummaryColumns+`, p.requested_area_id IS NOT NULL
		FROM public.responder_profiles p
		JOIN public.identity_accounts a ON a.id = p.user_id AND a.status = 'active'
		WHERE p.verification_status <> 'not_applied' AND ($1::boolean OR p.region_id = ANY($2::uuid[]))
			AND ($3::uuid IS NULL OR p.region_id = $3)
			AND ($4::text = '' OR p.verification_status = $4)
			AND ($5::boolean IS NULL OR (p.requested_area_id IS NOT NULL) = $5)
			AND ($6::uuid IS NULL OR p.user_id > $6)
		ORDER BY p.user_id LIMIT $7`, p.GlobalScope, p.Regions, p.RegionID, p.Status, p.AreaReviewPending, p.After, p.Limit)
}

func Responder(ctx context.Context, tx pgx.Tx, id pgtype.UUID, globalScope bool, regions []pgtype.UUID, lock bool) pgx.Row {
	query := "SELECT " + responderDetailColumns + scopedResponderApplication
	if lock {
		query += " FOR UPDATE OF p"
	}
	return tx.QueryRow(ctx, query, id, globalScope, regions)
}

func LockApplicant(ctx context.Context, tx pgx.Tx, id pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT a.id"+scopedResponderApplication+" FOR SHARE OF a NOWAIT", id, globalScope, regions)
}

func VerificationContact(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
				SELECT verification_contact_type, verification_contact_value FROM public.responder_profiles WHERE user_id = $1`, id)
}
