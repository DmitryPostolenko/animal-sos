package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s OutboxDelivery) ScheduleResponseEvaluation(ctx context.Context, p contract.ResponseEvaluationSchedule) error {
	return s.q.ScheduleResponseEvaluation(ctx, sqlc.ScheduleResponseEvaluationParams{
		EventID: pgtype.UUID(p.EventID), DispatchGeneration: p.DispatchGeneration,
		DueAt: pgtype.Timestamptz{Time: p.DueAt, Valid: true},
	})
}
