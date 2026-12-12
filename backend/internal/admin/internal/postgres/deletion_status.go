package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type DeletionPageParams struct {
	GlobalScope bool
	Regions     []pgtype.UUID
	RegionID    pgtype.UUID
	Status      string
	After       pgtype.UUID
	Limit       int
}

func DeletionPage(ctx context.Context, tx pgx.Tx, p DeletionPageParams) (pgx.Rows, error) {
	return tx.Query(ctx, `SELECT id,status,requested_at,cleanup_due_at,completed_at FROM public.deletion_jobs
		WHERE ($1::boolean OR region_id=ANY($2::uuid[]))
		AND ($3::uuid IS NULL OR region_id=$3) AND ($4='' OR status=$4)
		AND ($5::uuid IS NULL OR id>$5) ORDER BY id LIMIT $6`, p.GlobalScope, p.Regions, p.RegionID, p.Status, p.After, p.Limit)
}
