package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Delivery) Dispatch(ctx context.Context, event, id value.ID, kind string) (bool, error) {
	ok, err := s.q.DeliverDispatchNotifications(ctx, sqlc.DeliverDispatchNotificationsParams{EventID: pgtype.UUID(event), CaseID: pgtype.UUID(id), NoticeType: kind})
	return ok, fence(err)
}

func (s Delivery) Observe(ctx context.Context, id value.ID, generation int32, state string, due *time.Time) error {
	p := sqlc.StoreResponseStateParams{CaseID: pgtype.UUID(id), DispatchGeneration: generation, ResponseState: state}
	if due != nil {
		p.DueAt = pgtype.Timestamptz{Time: *due, Valid: true}
	}
	return s.q.StoreResponseState(ctx, p)
}

func (s Delivery) Signal(ctx context.Context, id value.ID, kind string, due time.Time) error {
	return s.q.RecordOperatorSignal(ctx, sqlc.RecordOperatorSignalParams{CaseID: pgtype.UUID(id), Kind: kind, DueAt: pgtype.Timestamptz{Time: due, Valid: true}})
}

func (s Delivery) Schedule(ctx context.Context, event value.ID, generation int32, due time.Time) error {
	return s.q.ScheduleResponseEvaluation(ctx, sqlc.ScheduleResponseEvaluationParams{EventID: pgtype.UUID(event), DispatchGeneration: generation, DueAt: pgtype.Timestamptz{Time: due, Valid: true}})
}

func (s Delivery) Candidates(ctx context.Context, id value.ID) (bool, error) {
	ok, err := s.q.HasResponseCandidates(ctx, pgtype.UUID(id))
	return ok, fence(err)
}

func (s Delivery) Stalled(ctx context.Context, t job.ResponseThresholds, limit int32) ([]job.StalledCase, error) {
	rows, err := s.q.LockStalledCases(ctx, sqlc.LockStalledCasesParams{UrgentMs: t.Urgent.Milliseconds(), StandardMs: t.Standard.Milliseconds(), BatchSize: limit})
	if err != nil {
		return nil, err
	}
	out := make([]job.StalledCase, 0, len(rows))
	for _, row := range rows {
		out = append(out, job.StalledCase{ID: value.ID(row.ID), UpdatedAt: row.UpdatedAt.Time, Urgency: row.Urgency})
	}
	return out, nil
}
