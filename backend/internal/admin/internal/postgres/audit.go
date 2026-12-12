package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type RecordAuditParams struct {
	ActorID    pgtype.UUID
	Action     string
	TargetType string
	TargetID   pgtype.UUID
	RegionID   pgtype.UUID
	Reason     string
}

func RecordAudit(ctx context.Context, tx pgx.Tx, p RecordAuditParams) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
		INSERT INTO public.staff_audit_events (actor_id, action, target_type, target_id, region_id, reason)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))`, p.ActorID, p.Action, p.TargetType, p.TargetID, p.RegionID, p.Reason)
}

type AuditPageParams struct {
	GlobalScope bool
	Regions     []pgtype.UUID
	RegionID    pgtype.UUID
	ActorID     pgtype.UUID
	Action      string
	TargetType  string
	TargetID    pgtype.UUID
	CreatedAt   pgtype.Timestamptz
	ID          pgtype.UUID
	Limit       int
}

func AuditPage(ctx context.Context, tx pgx.Tx, p AuditPageParams) (pgx.Rows, error) {
	return tx.Query(ctx, `
		SELECT id, actor_id, action, target_type, target_id, region_id, reason, request_id, created_at
		FROM public.staff_audit_events
		WHERE ($1::boolean OR region_id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR region_id = $3)
		  AND ($4::uuid IS NULL OR actor_id = $4)
		  AND ($5::text = '' OR action = $5)
		  AND ($6::text = '' OR target_type = $6)
		  AND ($7::uuid IS NULL OR target_id = $7)
		  AND ($8::timestamptz IS NULL OR (created_at, id) < ($8, $9::uuid))
		ORDER BY created_at DESC, id DESC
		LIMIT $10`, p.GlobalScope, p.Regions, p.RegionID, p.ActorID, p.Action, p.TargetType, p.TargetID, p.CreatedAt, p.ID, p.Limit)
}
