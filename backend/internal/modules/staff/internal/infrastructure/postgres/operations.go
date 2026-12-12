package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const taskColumns = `id, region_id, kind, case_id, created_at, due_at,
	CASE WHEN resolved_at IS NULL THEN 'open' ELSE 'resolved' END`

func (s Store) TaskPage(ctx context.Context, p application.TaskPageParams) ([]application.OperatorTask, error) {
	rows, err := s.tx.Query(ctx, `SELECT `+taskColumns+` FROM public.operator_tasks
		WHERE ($1::boolean OR region_id = ANY($2::uuid[])) AND ($3::uuid IS NULL OR region_id = $3)
		  AND ($4::text = '' OR kind = $4)
		  AND ($5::text = '' OR (resolved_at IS NULL) = ($5 = 'open'))
		  AND ($6::uuid IS NULL OR id > $6) ORDER BY id LIMIT $7`, p.GlobalScope, dbtx.UUIDs(p.Regions), pgtype.UUID(p.RegionID), p.Kind, p.State, pgtype.UUID(p.After), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]application.OperatorTask{}, rows, func(row pgx.CollectableRow) (application.OperatorTask, error) {
		var out application.OperatorTask
		err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.RegionID), &out.Kind, (*pgtype.UUID)(&out.CaseID), &out.CreatedAt, &out.DueAt, &out.State)
		return out, err
	})
}

func (s Store) LockTask(ctx context.Context, targetID value.ID, globalScope bool, regions []value.ID) (application.OperatorTask, error) {
	row := s.tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM public.operator_tasks
		WHERE id=$1 AND ($2::boolean OR region_id=ANY($3::uuid[])) FOR UPDATE`, pgtype.UUID(targetID), globalScope, dbtx.UUIDs(regions))
	var out application.OperatorTask
	err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.RegionID), &out.Kind, (*pgtype.UUID)(&out.CaseID), &out.CreatedAt, &out.DueAt, &out.State)
	return out, dbtx.Result(err)
}

func (s Store) ResolveTask(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, "UPDATE public.operator_tasks SET resolved_at=clock_timestamp() WHERE id=$1", pgtype.UUID(id))
	return err
}
