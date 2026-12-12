package admin

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func readDeletionPage(ctx context.Context, tx pgx.Tx, scope directoryScope, filters directoryFilters, after pgtype.UUID, limit int) ([]deletion.Status, error) {
	rows, err := postgres.DeletionPage(ctx, tx, postgres.DeletionPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    filters.RegionID,
		Status:      filters.Status,
		After:       after,
		Limit:       limit,
	})
	if err != nil {
		return nil, err
	}
	result := make([]deletion.Status, 0, limit)
	defer rows.Close()
	for rows.Next() {
		job := deletion.Status{ExceptionCodes: []string{}}
		if err = rows.Scan(&job.ID, &job.State, &job.RequestedAt, &job.CleanupDueAt, &job.CompletedAt); err != nil {
			return nil, err
		}
		result = append(result, job)
	}
	return result, rows.Err()
}
