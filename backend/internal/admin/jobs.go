package admin

import (
	"context"

	"github.com/gin-gonic/gin"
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
const staffJobs = `WITH raw_jobs AS (
	SELECT j.id, c.id AS case_id, c.region_id, 'outbox' AS source,
		CASE j.kind WHEN 'evaluate_case_dispatch' THEN 'dispatch'
			WHEN 'evaluate_case_response' THEN 'case_escalation' ELSE 'notification_delivery' END AS kind,
		j.status, j.attempts, j.available_at, j.lease_until, j.last_error_code
	FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id
	JOIN public.cases c ON c.id=e.case_id
	WHERE j.kind IN ('evaluate_case_dispatch','evaluate_case_response','case_assigned',
		'case_assignment_released','case_message','case_progress','case_location_changed',
		'case_updated','case_completed','case_cancelled')
	UNION ALL
	SELECT j.id, n.case_id, c.region_id, 'push', 'notification_delivery',
		j.status, j.attempts, j.available_at, j.lease_until, j.last_error_code
	FROM public.outbound_push_jobs j JOIN public.in_app_notifications n ON n.id=j.notification_id
	LEFT JOIN public.cases c ON c.id=n.case_id
), jobs AS (
	SELECT id, source, case_id, region_id, kind, attempts,
		CASE WHEN status='pending' AND attempts=0 THEN 'ready'
			WHEN status='pending' THEN 'retrying'
			WHEN status='leased' AND lease_until <= statement_timestamp() THEN 'retrying'
			WHEN status='leased' THEN 'running'
			WHEN status='done' THEN 'succeeded'
			WHEN status='superseded' THEN 'cancelled'
			WHEN status='failed' THEN 'failed' END AS state,
		coalesce(lease_until, available_at) AS due_at,
		CASE WHEN status='leased' AND lease_until <= statement_timestamp() THEN 'LEASE_EXPIRED'
			WHEN last_error_code IN ('DISPATCH_SUPERSEDED','GRANT_OR_EVENT_STALE','RELATIONSHIP_BLOCKED',
				'ATTEMPTS_EXHAUSTED','DELIVERY_FAILED','EXPIRED','STALE_TARGET','TRANSIENT',
				'THROTTLED','PROVIDER_AUTH','TOKEN_UNAVAILABLE','UNREGISTERED','PROVIDER_REJECTED')
			THEN last_error_code END AS last_safe_error
	FROM raw_jobs
) `

const jobColumns = `id, region_id, kind, state, attempts, due_at, last_safe_error`

func (s *Service) listJobs(c *gin.Context) {
	listDirectory(s, c, "job", readJobPage, func(j jobSummary) pgtype.UUID { return j.ID })
}

func readJobPage(ctx context.Context, tx pgx.Tx, scope directoryScope, f directoryFilters, after pgtype.UUID, limit int) ([]jobSummary, error) {
	rows, err := tx.Query(ctx, staffJobs+`SELECT `+jobColumns+` FROM jobs
		WHERE ($1::boolean OR region_id=ANY($2::uuid[])) AND ($3::uuid IS NULL OR region_id=$3)
		  AND ($4::text='' OR kind=$4) AND ($5::text='' OR state=$5)
		  AND ($6::uuid IS NULL OR id > $6) ORDER BY id LIMIT $7`,
		scope.global, scope.regions, f.RegionID, f.Kind, f.State, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]jobSummary{}, rows, pgx.RowToStructByPos[jobSummary])
}

// Reset the finite retry budget on the same durable row. Device revision,
// event, dispatch generation, deduplication key and original expiry are
// immutable here. The worker checks all grants again when it consumes the job.
const requeuePush = `UPDATE public.outbound_push_jobs j
	SET status='pending', attempts=0, available_at=clock_timestamp(), last_error_code=NULL
	WHERE j.id=$1 AND j.status='failed' AND j.last_error_code IN
		('ATTEMPTS_EXHAUSTED','TRANSIENT','THROTTLED','PROVIDER_AUTH','TOKEN_UNAVAILABLE')
	AND EXISTS (SELECT 1 FROM public.live_push_job_grants g WHERE g.id=j.id)`

const requeueOutbox = `UPDATE public.outbox_jobs j
	SET status='pending', attempts=0, last_error_code=NULL,
		available_at=CASE WHEN j.kind='evaluate_case_response'
			THEN greatest(clock_timestamp(), j.available_at, (
				SELECT o.due_at FROM public.case_response_observations o
				WHERE o.case_id=$2 AND o.dispatch_generation=j.dispatch_generation))
			ELSE clock_timestamp() END
	WHERE j.id=$1 AND j.status='failed' AND j.last_error_code='ATTEMPTS_EXHAUSTED'
	AND CASE WHEN j.kind IN ('evaluate_case_dispatch','evaluate_case_response') THEN
		EXISTS (SELECT 1 FROM public.current_dispatch_jobs g WHERE g.id=j.id)
		AND CASE WHEN j.kind='evaluate_case_dispatch' THEN NOT EXISTS (
			SELECT 1 FROM public.case_response_observations o
			WHERE o.case_id=$2 AND o.dispatch_generation=j.dispatch_generation)
		ELSE EXISTS (
			SELECT 1 FROM public.case_response_observations o
			WHERE o.case_id=$2 AND o.dispatch_generation=j.dispatch_generation AND o.due_at IS NOT NULL)
			AND NOT EXISTS (SELECT 1 FROM public.operator_tasks t WHERE t.case_id=$2
				AND t.dispatch_generation=j.dispatch_generation AND t.kind IN ('no_candidates','no_response'))
		END
	ELSE EXISTS (SELECT 1 FROM public.participant_job_audience a WHERE a.job_id=j.id) END`

func requeueJob(ctx context.Context, tx pgx.Tx, scope directoryScope, request directoryRequest, event auditEntry) (jobSummary, error) {
	var result jobSummary
	var source string
	var caseID pgtype.UUID
	// Authorize both the original action and replay. Lock the parent case
	// before the job in the same order as lifecycle and worker transactions.
	err := tx.QueryRow(ctx, staffJobs+`SELECT source, case_id FROM jobs
		WHERE id=$1 AND ($2::boolean OR region_id=ANY($3::uuid[]))`,
		event.TargetID, scope.global, scope.regions).Scan(&source, &caseID)
	if err != nil {
		return result, err
	}
	if caseID.Valid {
		err := tx.QueryRow(ctx, `SELECT c.region_id FROM public.cases c
			JOIN public.service_regions r ON r.id=c.region_id
			WHERE c.id=$1 AND ($2::boolean OR c.region_id=ANY($3::uuid[])) FOR SHARE OF c,r`,
			caseID, scope.global, scope.regions).Scan(&event.RegionID)
		if err != nil {
			return result, err
		}
	}
	replay, err := request.replay(ctx, tx, event.ActorID)
	if err != nil {
		return result, err
	}
	if !replay.Valid {
		query, args := requeuePush, []any{event.TargetID}
		if source == "outbox" {
			query, args = requeueOutbox, []any{event.TargetID, caseID}
		}
		tag, err := tx.Exec(ctx, query, args...)
		if err != nil {
			return result, err
		}
		if tag.RowsAffected() != 1 {
			return result, errJobNotRetryable
		}
	}
	err = tx.QueryRow(ctx, staffJobs+`SELECT `+jobColumns+` FROM jobs
		WHERE id=$1 AND source=$2 AND ($3::boolean OR region_id=ANY($4::uuid[]))`,
		event.TargetID, source, scope.global, scope.regions).Scan(
		&result.ID, &result.RegionID, &result.Kind, &result.State, &result.Attempts, &result.DueAt, &result.LastSafeError)
	if err != nil || replay.Valid {
		return result, err
	}
	return result, request.record(ctx, tx, result.ID, event)
}
