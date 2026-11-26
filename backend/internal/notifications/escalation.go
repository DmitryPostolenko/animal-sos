package notifications

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ResponseThresholds are the waiting periods before staff are alerted about unclaimed or stalled cases.
type ResponseThresholds struct {
	Urgent   time.Duration
	Standard time.Duration
}

var defaultResponseThresholds = ResponseThresholds{Urgent: 15 * time.Minute, Standard: time.Hour}

func (t ResponseThresholds) period(urgency string) time.Duration {
	if urgency == "urgent" {
		return t.Urgent
	}
	return t.Standard
}

func (t ResponseThresholds) deadline(from pgtype.Timestamptz, urgency string) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: from.Time.Add(t.period(urgency)), Valid: true}
}

func dispatchAndObserve(ctx context.Context, q *sqlc.Queries, eventID pgtype.UUID, event sqlc.ReadFencedNotificationRow, thresholds ResponseThresholds) error {
	notice := "eligible_case_opened"
	if event.EventType == "assignment_released" || event.EventType == "reopened" {
		notice = "eligible_case_reopened"
	}
	// Bound candidate matching to the case from the locked, fenced event.
	candidates, err := q.DeliverDispatchNotifications(ctx, sqlc.DeliverDispatchNotificationsParams{
		EventID: eventID, CaseID: event.CaseID, NoticeType: notice,
	})
	if err != nil {
		return err
	}
	observation := sqlc.StoreResponseStateParams{
		CaseID: event.CaseID, DispatchGeneration: event.DispatchGeneration, ResponseState: "no_candidates",
	}
	if candidates {
		observation.ResponseState = "waiting_for_acceptance"
		observation.DueAt = thresholds.deadline(event.SourceAt, event.Urgency)
	}
	if err := q.StoreResponseState(ctx, observation); err != nil {
		return err
	}
	if !candidates {
		return q.RecordOperatorSignal(ctx, sqlc.RecordOperatorSignalParams{CaseID: event.CaseID, Kind: "no_candidates", DueAt: event.SourceAt})
	}
	return q.ScheduleResponseEvaluation(ctx, sqlc.ScheduleResponseEvaluationParams{
		EventID: eventID, DispatchGeneration: event.DispatchGeneration, DueAt: observation.DueAt,
	})
}

func evaluateResponse(ctx context.Context, q *sqlc.Queries, event sqlc.ReadFencedNotificationRow) error {
	candidates, err := q.HasResponseCandidates(ctx, event.CaseID)
	if err != nil {
		return err
	}
	kind := "no_response"
	if !candidates {
		kind = "no_candidates"
		err := q.StoreResponseState(ctx, sqlc.StoreResponseStateParams{
			CaseID: event.CaseID, DispatchGeneration: event.DispatchGeneration, ResponseState: kind, DueAt: event.DueAt,
		})
		if err != nil {
			return err
		}
	}
	return q.RecordOperatorSignal(ctx, sqlc.RecordOperatorSignalParams{CaseID: event.CaseID, Kind: kind, DueAt: event.DueAt})
}

func signalStalledCases(ctx context.Context, pool *pgxpool.Pool, thresholds ResponseThresholds) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		rows, err := q.LockStalledCases(ctx, sqlc.LockStalledCasesParams{
			UrgentMs: thresholds.Urgent.Milliseconds(), StandardMs: thresholds.Standard.Milliseconds(), BatchSize: workerBatchSize,
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := q.RecordOperatorSignal(ctx, sqlc.RecordOperatorSignalParams{
				CaseID: row.ID, Kind: "stalled", DueAt: thresholds.deadline(row.UpdatedAt, row.Urgency),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
