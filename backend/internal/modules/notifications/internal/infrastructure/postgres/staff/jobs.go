package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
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

func (s Store) JobPage(ctx context.Context, p contract.StaffJobPageParams) ([]contract.JobSummary, error) {
	rows, err := s.tx.Query(ctx, staffJobs+`SELECT `+jobColumns+` FROM jobs
		WHERE ($1::boolean OR region_id=ANY($2::uuid[])) AND ($3::uuid IS NULL OR region_id=$3)
		  AND ($4::text='' OR kind=$4) AND ($5::text='' OR state=$5)
		  AND ($6::uuid IS NULL OR id > $6) ORDER BY id LIMIT $7`, p.GlobalScope, dbtx.UUIDs(p.Regions), pgtype.UUID(p.RegionID), p.Kind, p.State, pgtype.UUID(p.After), p.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]contract.JobSummary{}, rows, func(row pgx.CollectableRow) (contract.JobSummary, error) {
		var out contract.JobSummary
		err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.RegionID), &out.Kind, &out.State, &out.Attempts, &out.DueAt, &out.LastSafeError)
		return out, err
	})
}

func (s Store) JobSource(ctx context.Context, targetID value.ID, globalScope bool, regions []value.ID) (contract.StaffJobSourceResult, error) {
	row := s.tx.QueryRow(ctx, staffJobs+`SELECT source, case_id FROM jobs
		WHERE id=$1 AND ($2::boolean OR region_id=ANY($3::uuid[]))`, pgtype.UUID(targetID), globalScope, dbtx.UUIDs(regions))
	var out contract.StaffJobSourceResult
	err := row.Scan(&out.Source, (*pgtype.UUID)(&out.CaseID))
	return out, dbtx.Result(err)
}

func (s Store) LockJobCase(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `SELECT c.region_id FROM public.cases c
			JOIN public.service_regions r ON r.id=c.region_id
			WHERE c.id=$1 AND ($2::boolean OR c.region_id=ANY($3::uuid[])) FOR SHARE OF c,r`, pgtype.UUID(caseID), globalScope, dbtx.UUIDs(regions))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) Requeue(ctx context.Context, targetID value.ID, source string, caseID value.ID) (int64, error) {
	if source == "outbox" {
		tag, err := s.tx.Exec(ctx, requeueOutbox, pgtype.UUID(targetID), pgtype.UUID(caseID))
		return tag.RowsAffected(), err
	}
	tag, err := s.tx.Exec(ctx, requeuePush, pgtype.UUID(targetID))
	return tag.RowsAffected(), err
}

func (s Store) JobDetail(ctx context.Context, targetID value.ID, source string, globalScope bool, regions []value.ID) (contract.JobSummary, error) {
	row := s.tx.QueryRow(ctx, staffJobs+`SELECT `+jobColumns+` FROM jobs
		WHERE id=$1 AND source=$2 AND ($3::boolean OR region_id=ANY($4::uuid[]))`, pgtype.UUID(targetID), source, globalScope, dbtx.UUIDs(regions))
	var out contract.JobSummary
	err := row.Scan((*pgtype.UUID)(&out.ID), (*pgtype.UUID)(&out.RegionID), &out.Kind, &out.State, &out.Attempts, &out.DueAt, &out.LastSafeError)
	return out, dbtx.Result(err)
}

func (s Store) Operations(ctx context.Context, globalScope bool, regions []value.ID, regionID value.ID) (contract.QueueHealth, error) {
	// Use the worker's statement clock and lease deadline. A due job still
	// needs disposition even if the worker subsequently discards its target.
	row := s.tx.QueryRow(ctx, staffJobs+`
			, scoped AS (
				SELECT kind, state, due_at,
					CASE WHEN kind = 'notification_delivery' AND state IN ('ready','retrying')
						AND due_at <= statement_timestamp() THEN due_at END AS notification_due_at
				FROM jobs WHERE ($1::boolean OR region_id = ANY($2::uuid[]))
				 AND ($3::uuid IS NULL OR region_id = $3)
			)
			SELECT count(*) FILTER (WHERE state = 'failed'),
			       count(*) FILTER (WHERE kind = 'notification_delivery' AND state IN ('ready','running','retrying','failed')),
			       min(due_at) FILTER (WHERE state IN ('ready','retrying')),
			       statement_timestamp(), count(notification_due_at), min(notification_due_at)
			FROM scoped`, globalScope, dbtx.UUIDs(regions), pgtype.UUID(regionID))
	var out contract.QueueHealth
	err := row.Scan(&out.FailedJobs, &out.UndeliveredNotifications, &out.OldestPendingJobDueAt,
		&out.ObservedAt, &out.DueNotificationJobs, &out.OldestDueNotificationAt)
	return out, dbtx.Result(err)
}
