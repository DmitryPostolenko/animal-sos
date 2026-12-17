package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) DeletionPage(ctx context.Context, p contract.StaffDeletionPageParams) ([]contract.Status, error) {
	rows, err := s.tx.Query(ctx, `SELECT id,status,requested_at,cleanup_due_at,completed_at FROM public.deletion_jobs
		WHERE ($1::boolean OR region_id=ANY($2::uuid[]))
		AND ($3::uuid IS NULL OR region_id=$3) AND ($4='' OR status=$4)
		AND ($5::uuid IS NULL OR id>$5) ORDER BY id LIMIT $6`, p.GlobalScope, dbtx.UUIDs(p.Regions), pgtype.UUID(p.RegionID), p.Status, pgtype.UUID(p.After), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]contract.Status{}, rows, func(row pgx.CollectableRow) (contract.Status, error) {
		var out contract.Status
		out.ExceptionCodes = []string{}
		err := row.Scan((*pgtype.UUID)(&out.ID), &out.State, &out.RequestedAt, &out.CleanupDueAt, &out.CompletedAt)

		return out, err
	})
}
