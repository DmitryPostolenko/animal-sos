package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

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

type JobPageParams struct {
	GlobalScope bool
	Regions     []pgtype.UUID
	RegionID    pgtype.UUID
	Kind        string
	State       string
	After       pgtype.UUID
	Limit       int
}

func JobPage(ctx context.Context, tx pgx.Tx, p JobPageParams) (pgx.Rows, error) {
	return tx.Query(ctx, staffJobs+`SELECT `+jobColumns+` FROM jobs
		WHERE ($1::boolean OR region_id=ANY($2::uuid[])) AND ($3::uuid IS NULL OR region_id=$3)
		  AND ($4::text='' OR kind=$4) AND ($5::text='' OR state=$5)
		  AND ($6::uuid IS NULL OR id > $6) ORDER BY id LIMIT $7`, p.GlobalScope, p.Regions, p.RegionID, p.Kind, p.State, p.After, p.Limit)
}

func JobSource(ctx context.Context, tx pgx.Tx, targetID pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, staffJobs+`SELECT source, case_id FROM jobs
		WHERE id=$1 AND ($2::boolean OR region_id=ANY($3::uuid[]))`, targetID, globalScope, regions)
}

func LockJobCase(ctx context.Context, tx pgx.Tx, caseID pgtype.UUID, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `SELECT c.region_id FROM public.cases c
			JOIN public.service_regions r ON r.id=c.region_id
			WHERE c.id=$1 AND ($2::boolean OR c.region_id=ANY($3::uuid[])) FOR SHARE OF c,r`, caseID, globalScope, regions)
}

func Requeue(ctx context.Context, tx pgx.Tx, targetID pgtype.UUID, source string, caseID pgtype.UUID) (pgconn.CommandTag, error) {
	if source == "outbox" {
		return tx.Exec(ctx, requeueOutbox, targetID, caseID)
	}
	return tx.Exec(ctx, requeuePush, targetID)
}

func JobDetail(ctx context.Context, tx pgx.Tx, targetID pgtype.UUID, source string, globalScope bool, regions []pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, staffJobs+`SELECT `+jobColumns+` FROM jobs
		WHERE id=$1 AND source=$2 AND ($3::boolean OR region_id=ANY($4::uuid[]))`, targetID, source, globalScope, regions)
}
