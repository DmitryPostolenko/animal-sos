package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const taskColumns = `id, region_id, kind, case_id, created_at, due_at,
	CASE WHEN resolved_at IS NULL THEN 'open' ELSE 'resolved' END`

type TaskPageParams struct {
	GlobalScope bool
	Regions     []pgtype.UUID
	RegionID    pgtype.UUID
	Kind        string
	State       string
	After       pgtype.UUID
	Limit       int
}

func TaskPage(ctx context.Context, tx pgx.Tx, p TaskPageParams) (pgx.Rows, error) {
	return tx.Query(ctx, `SELECT `+taskColumns+` FROM public.operator_tasks
		WHERE ($1::boolean OR region_id = ANY($2::uuid[])) AND ($3::uuid IS NULL OR region_id = $3)
		  AND ($4::text = '' OR kind = $4)
		  AND ($5::text = '' OR (resolved_at IS NULL) = ($5 = 'open'))
		  AND ($6::uuid IS NULL OR id > $6) ORDER BY id LIMIT $7`, p.GlobalScope, p.Regions, p.RegionID, p.Kind, p.State, p.After, p.Limit)
}

func Operations(ctx context.Context, tx pgx.Tx, globalScope bool, regions []pgtype.UUID, regionID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, staffJobs+`
			SELECT count(*) FILTER (WHERE state = 'failed'),
			       count(*) FILTER (WHERE kind = 'notification_delivery' AND state IN ('ready','running','retrying','failed')),
			       min(due_at) FILTER (WHERE state IN ('ready','retrying'))
			FROM jobs WHERE ($1::boolean OR region_id = ANY($2::uuid[]))
			 AND ($3::uuid IS NULL OR region_id = $3)`, globalScope, regions, regionID)
}

func LockTask(ctx context.Context, tx pgx.Tx, targetID pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM public.operator_tasks
		WHERE id=$1 AND ($2::boolean OR region_id=ANY($3::uuid[])) FOR UPDATE`, targetID, globalScope, regions)
}

func ResolveTask(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "UPDATE public.operator_tasks SET resolved_at=clock_timestamp() WHERE id=$1", id)
}
