package admin

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var errJobNotRetryable = &staffProblem{status: 409, code: "JOB_NOT_RETRYABLE"}

type jobSummary struct {
	ID            pgtype.UUID        `json:"id"`
	RegionID      pgtype.UUID        `json:"region_id"`
	Kind          string             `json:"kind"`
	State         string             `json:"state"`
	Attempts      int32              `json:"attempts"`
	DueAt         pgtype.Timestamptz `json:"due_at"`
	LastSafeError pgtype.Text        `json:"last_safe_error"`
}

// All operations screens use the same projection. Only jobs with an implemented
// consumer appear here. A notification without a case has no regional grant.

func readJobPage(ctx context.Context, tx pgx.Tx, scope directoryScope, f directoryFilters, after pgtype.UUID, limit int) ([]jobSummary, error) {
	rows, err := postgres.JobPage(ctx, tx, postgres.JobPageParams{
		GlobalScope: scope.global,
		Regions:     scope.regions,
		RegionID:    f.RegionID,
		Kind:        f.Kind,
		State:       f.State,
		After:       after,
		Limit:       limit,
	})
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]jobSummary{}, rows, pgx.RowToStructByPos[jobSummary])
}

// Reset the finite retry budget on the same durable row. Device revision,
// event, dispatch generation, deduplication key and original expiry are
// immutable here. The worker checks all grants again when it consumes the job.

func requeueJob(ctx context.Context, tx pgx.Tx, scope directoryScope, request directoryRequest, event auditEntry) (jobSummary, error) {
	var result jobSummary
	var source string
	var caseID pgtype.UUID
	// Authorize both the original action and replay. Lock the parent case
	// before the job in the same order as lifecycle and worker transactions.
	err := postgres.JobSource(ctx, tx, event.TargetID, scope.global, scope.regions).Scan(&source, &caseID)
	if err != nil {
		return result, err
	}
	if caseID.Valid {
		err := postgres.LockJobCase(ctx, tx, caseID, scope.global, scope.regions).Scan(&event.RegionID)
		if err != nil {
			return result, err
		}
	}
	replay, err := request.replay(ctx, tx, event.ActorID)
	if err != nil {
		return result, err
	}
	if !replay.Valid {
		tag, err := postgres.Requeue(ctx, tx, event.TargetID, source, caseID)
		if err != nil {
			return result, err
		}
		if tag.RowsAffected() != 1 {
			return result, errJobNotRetryable
		}
	}
	err = postgres.JobDetail(ctx, tx, event.TargetID, source, scope.global, scope.regions).Scan(
		&result.ID, &result.RegionID, &result.Kind, &result.State, &result.Attempts, &result.DueAt, &result.LastSafeError)
	if err != nil || replay.Valid {
		return result, err
	}
	return result, request.record(ctx, tx, result.ID, event)
}
