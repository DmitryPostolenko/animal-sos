package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Queue struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

func NewQueue(pool *pgxpool.Pool) Queue { return Queue{pool: pool, q: sqlc.New(pool)} }

func (s Queue) Work(acknowledge func(pgx.Tx) casecontract.OutboxAcknowledger) application.Work[job.Delivery] {
	return func(ctx context.Context, run func(context.Context, job.Delivery) error) error {
		return unitofwork.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
			return run(ctx, Delivery{q: sqlc.New(tx), OutboxAcknowledger: acknowledge(tx)})
		})
	}
}

func (s Queue) Claim(ctx context.Context, kinds []string, limit, attempts, seconds int32) ([]job.Lease, error) {
	rows, err := s.q.ClaimNotificationJobs(ctx, sqlc.ClaimNotificationJobsParams{Kinds: kinds, BatchSize: limit, MaxAttempts: attempts, LeaseSeconds: seconds})
	if err != nil {
		return nil, err
	}
	out := make([]job.Lease, 0, len(rows))
	for _, row := range rows {
		out = append(out, job.Lease{ID: value.ID(row.ID), EventID: value.ID(row.EventID), LeaseToken: value.ID(row.LeaseToken), Attempts: row.Attempts})
	}
	return out, nil
}

func (s Queue) Retry(ctx context.Context, item job.Lease, attempts, delay int32) error {
	return s.q.RetryNotificationJob(ctx, sqlc.RetryNotificationJobParams{ID: pgtype.UUID(item.ID), LeaseToken: pgtype.UUID(item.LeaseToken), MaxAttempts: attempts, DelayMs: delay})
}

func (s Queue) Moderation(ctx context.Context, limit int) (int, error) {
	tag, err := s.pool.Exec(ctx, `
		WITH pending AS MATERIALIZED (
			SELECT n.id, n.recipient_id, n.report_id, n.message_key, n.created_at
			FROM public.moderation_notices n
			JOIN public.identity_accounts a ON a.id=n.recipient_id AND a.status='active'
			WHERE n.delivered_at IS NULL
			ORDER BY n.created_at, n.id LIMIT $1 FOR UPDATE OF n SKIP LOCKED
		), inserted AS (
			INSERT INTO public.in_app_notifications
				(event_id, recipient_id, type, report_id, report_reply_key, account_warning_key, created_at)
			SELECT id, recipient_id, CASE WHEN report_id IS NULL THEN 'account_warning' ELSE 'report_reply' END,
				report_id, CASE WHEN report_id IS NOT NULL THEN message_key END,
				CASE WHEN report_id IS NULL THEN message_key END, created_at
			FROM pending ON CONFLICT (event_id, recipient_id, channel) DO NOTHING
		)
		UPDATE public.moderation_notices n SET delivered_at=clock_timestamp()
		FROM pending WHERE n.id=pending.id`, limit)
	return int(tag.RowsAffected()), err
}

type Delivery struct {
	casecontract.OutboxAcknowledger
	q *sqlc.Queries
}

// Block and assignment changes lock the case before touching its jobs.
func (s Delivery) Event(ctx context.Context, item job.Lease) (job.Event, error) {
	eventID := pgtype.UUID(item.EventID)
	if _, err := s.q.LockNotificationCase(ctx, eventID); err != nil {
		return job.Event{}, fence(err)
	}
	row, err := s.q.ReadFencedNotification(ctx, sqlc.ReadFencedNotificationParams{ID: pgtype.UUID(item.ID), EventID: eventID, LeaseToken: pgtype.UUID(item.LeaseToken)})
	if err != nil {
		return job.Event{}, fence(err)
	}
	event := job.Event{Kind: row.Kind, EventType: row.EventType, Urgency: row.Urgency, CaseID: value.ID(row.CaseID), SourceAt: row.SourceAt.Time, DispatchGeneration: row.DispatchGeneration,
		CurrentDispatch: row.CurrentDispatch, Evaluated: row.Evaluated, ResponseSignaled: row.ResponseSignaled}
	if row.DueAt.Valid {
		event.DueAt = &row.DueAt.Time
	}
	return event, nil
}

func fence(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return job.ErrLeaseLost
	}
	return err
}

func (s Delivery) Notify(ctx context.Context, id value.ID, notice string) (bool, error) {
	current, err := s.q.DeliverParticipantNotifications(ctx, sqlc.DeliverParticipantNotificationsParams{JobID: pgtype.UUID(id), NoticeType: notice})
	return current, fence(err)
}
