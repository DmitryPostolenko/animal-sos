package admin

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) listDeletionJobs(c *gin.Context) {
	listDirectory(s, c, "deletion", readDeletionPage, func(job deletion.Status) pgtype.UUID { return job.ID })
}

func readDeletionPage(ctx context.Context, tx pgx.Tx, scope directoryScope, filters directoryFilters, after pgtype.UUID, limit int) ([]deletion.Status, error) {
	rows, err := tx.Query(ctx, `SELECT id,status,requested_at,cleanup_due_at,completed_at FROM public.deletion_jobs
		WHERE ($1::boolean OR region_id=ANY($2::uuid[]))
		AND ($3::uuid IS NULL OR region_id=$3) AND ($4='' OR status=$4)
		AND ($5::uuid IS NULL OR id>$5) ORDER BY id LIMIT $6`,
		scope.global, scope.regions, filters.RegionID, filters.Status, after, limit)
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
