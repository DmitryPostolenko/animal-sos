package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func LockModerationAccount(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT id,status,display_name,nullif(locale,''),created_at
		FROM public.identity_accounts WHERE id=$1 FOR NO KEY UPDATE`, id)
}

func AccountRegion(ctx context.Context, tx pgx.Tx, id pgtype.UUID, operational bool, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT region_id FROM (
		SELECT c.region_id FROM public.cases c
		WHERE (c.closed_at IS NULL OR (NOT $2::boolean AND c.closed_at>clock_timestamp()-interval '90 days'))
			AND (c.author_id=$1 OR EXISTS (
				SELECT 1 FROM public.case_assignments x WHERE x.case_id=c.id AND x.responder_id=$1 AND x.ended_at IS NULL))
		UNION
		SELECT region_id FROM public.reports WHERE target_type='user' AND target_id=$1
			AND (NOT $2::boolean OR status='pending_review')
		UNION
		SELECT suspension_region_id FROM public.identity_accounts
		WHERE id=$1 AND status='suspended' AND suspension_region_id IS NOT NULL AND NOT $2::boolean
	) related WHERE ($3::boolean OR region_id=ANY($4::uuid[])) ORDER BY region_id LIMIT 1`, id, operational, globalScope, regions)
}

func ContactEmail(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT email FROM public.identity_accounts
			WHERE id=$1 AND status IN ('active','suspended')
			AND EXISTS (SELECT 1 FROM public.identity_document_acceptances a WHERE a.account_id=$1)`, id)
}

type BlockPageParams struct {
	ID          pgtype.UUID
	Position    pgtype.UUID
	GlobalScope bool
	Regions     []pgtype.UUID
	Limit       int
}

func BlockPage(ctx context.Context, tx pgx.Tx, p BlockPageParams) (pgx.Rows, error) {
	return tx.Query(ctx, `SELECT b.id,b.blocker_id,b.blocked_user_id,b.created_at
			FROM public.user_blocks b WHERE $1 IN (b.blocker_id,b.blocked_user_id)
			AND ($2::uuid IS NULL OR b.id>$2)
			AND ($3::boolean OR EXISTS (
				SELECT 1 FROM public.cases c JOIN public.case_assignments a ON a.case_id=c.id
				WHERE c.region_id=ANY($4::uuid[])
				AND (c.closed_at IS NULL OR c.closed_at>clock_timestamp()-interval '90 days')
				AND ((c.author_id=b.blocker_id AND a.responder_id=b.blocked_user_id)
					OR (c.author_id=b.blocked_user_id AND a.responder_id=b.blocker_id))
			) OR EXISTS (
				SELECT 1 FROM public.reports r WHERE r.region_id=ANY($4::uuid[])
				AND r.target_type='user'
				AND ((r.reporter_id=b.blocker_id AND r.target_id=b.blocked_user_id)
					OR (r.reporter_id=b.blocked_user_id AND r.target_id=b.blocker_id))
			)) ORDER BY b.id LIMIT $5`, p.ID, p.Position, p.GlobalScope, p.Regions, p.Limit)
}

func ChangeUserStatus(ctx context.Context, tx pgx.Tx, id pgtype.UUID, status string, region pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `UPDATE public.identity_accounts SET status=$2,
				suspension_region_id=CASE WHEN $2='suspended' THEN $3::uuid END WHERE id=$1`, id, status, region)
}

func CheckStaffGrants(ctx context.Context, tx pgx.Tx, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM public.staff_grants WHERE account_id=$1 AND revoked_at IS NULL),
		EXISTS (SELECT 1 FROM public.staff_grants WHERE account_id=$1 AND revoked_at IS NULL AND role='admin'),
		EXISTS (SELECT 1 FROM public.staff_grants g JOIN public.identity_accounts a ON a.id=g.account_id
			WHERE g.account_id<>$1 AND g.revoked_at IS NULL AND g.role='admin' AND a.status='active')`, id)
}

func CoordinatedCases(ctx context.Context, tx pgx.Tx, target pgtype.UUID) (pgx.Rows, error) {
	return tx.Query(ctx, `SELECT c.id,c.region_id,c.version FROM public.cases c
		WHERE c.closed_at IS NULL AND (c.author_id=$1 OR EXISTS (
			SELECT 1 FROM public.case_assignments a WHERE a.case_id=c.id AND a.ended_at IS NULL AND a.responder_id=$1))
		ORDER BY c.id FOR UPDATE OF c`, target)
}

func FindNotice(ctx context.Context, tx pgx.Tx, notice pgtype.UUID, id pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT created_at FROM public.moderation_notices WHERE id=$1 AND recipient_id=$2", notice, id)
}

func InsertNotice(ctx context.Context, tx pgx.Tx, id pgtype.UUID, key string) pgx.Row {
	return tx.QueryRow(ctx, `INSERT INTO public.moderation_notices (recipient_id,message_key) VALUES($1,$2)
			RETURNING id,created_at`, id, key)
}
