package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

type UpdateResponderParams struct {
	ID             pgtype.UUID
	Outcome        string
	Capabilities   []string
	UsesProposal   bool
	ClearsProposal bool
}

func UpdateResponder(ctx context.Context, tx pgx.Tx, p UpdateResponderParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
		UPDATE public.responder_profiles SET
			verification_status = $2, approved_capabilities = $3, updated_at = statement_timestamp(),
			area_center = CASE WHEN $4 THEN requested_area_center ELSE area_center END,
			radius_m = CASE WHEN $4 THEN requested_radius_m ELSE radius_m END,
			requested_area_id = CASE WHEN $5 THEN NULL ELSE requested_area_id END,
			requested_area_center = CASE WHEN $5 THEN NULL ELSE requested_area_center END,
			requested_radius_m = CASE WHEN $5 THEN NULL ELSE requested_radius_m END
		WHERE user_id = $1`, p.ID, p.Outcome, p.Capabilities, p.UsesProposal, p.ClearsProposal)
}

type RecordReviewParams struct {
	ID           pgtype.UUID
	ActorID      pgtype.UUID
	Reason       string
	Outcome      string
	Capabilities []string
}

func RecordReview(ctx context.Context, tx pgx.Tx, p RecordReviewParams) pgx.Row {
	return tx.QueryRow(ctx, `
		INSERT INTO public.responder_reviews (responder_id, reviewer_id, reason, outcome, approved_capabilities)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, reviewer_id, reviewed_at, reason, outcome, approved_capabilities`, p.ID, p.ActorID, p.Reason, p.Outcome, p.Capabilities)
}

func Review(ctx context.Context, tx pgx.Tx, id pgtype.UUID, responderID pgtype.UUID, actorID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT id, reviewer_id, reviewed_at, reason, outcome, approved_capabilities
		FROM public.responder_reviews WHERE id = $1 AND responder_id = $2 AND reviewer_id = $3`, id, responderID, actorID)
}
