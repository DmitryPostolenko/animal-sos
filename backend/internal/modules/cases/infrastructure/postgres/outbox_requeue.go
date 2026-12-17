package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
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
