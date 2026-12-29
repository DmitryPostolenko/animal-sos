package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type OutboxRequeue struct{ tx pgx.Tx }

func BindOutboxRequeue(tx pgx.Tx) OutboxRequeue { return OutboxRequeue{tx: tx} }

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

func (s OutboxRequeue) RequeueCaseJob(ctx context.Context, p contract.OutboxRequeue) (int64, error) {
	tag, err := s.tx.Exec(ctx, requeueOutbox, pgtype.UUID(p.JobID), pgtype.UUID(p.CaseID))
	return tag.RowsAffected(), err
}

// The worker holds a region share lock through acknowledgement. With the
// region already locked for update, only touch terminal jobs. Taking case
// locks here would invert the worker's order. Delivery checks eligibility
// again under its normal fence. Refund only the attempt spent on the outage.
func (s OutboxRequeue) ResumeMissedDispatches(ctx context.Context, regionID value.ID) error {
	_, err := s.tx.Exec(ctx, `UPDATE public.outbox_jobs j
		SET status='pending', attempts=greatest(j.attempts-1, 0),
			last_error_code=NULL, available_at=statement_timestamp()
		FROM public.cases c JOIN public.case_events e ON e.case_id=c.id
		WHERE c.region_id=$1 AND c.status='open' AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
			AND j.event_id=e.id AND j.kind='evaluate_case_dispatch'
			AND j.status='superseded' AND j.last_error_code='DISPATCH_REGION_DISABLED'
			AND EXISTS (SELECT 1 FROM public.current_dispatch_jobs g WHERE g.id=j.id)
			AND NOT EXISTS (SELECT 1 FROM public.case_response_observations o
				WHERE o.case_id=c.id AND o.dispatch_generation=j.dispatch_generation)
			AND NOT EXISTS (SELECT 1 FROM public.in_app_notifications n
				WHERE n.event_id=j.event_id AND n.type IN ('eligible_case_opened','eligible_case_reopened'))`,
		pgtype.UUID(regionID))
	return err
}

func (s OutboxRequeue) RetireRestoredRegionHolds(ctx context.Context, regionID value.ID) error {
	return retireRestoredHolds(ctx, s.tx, nil, pgtype.UUID(regionID))
}
