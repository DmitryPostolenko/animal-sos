package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/moderationprojection"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Queue struct {
	pool   *pgxpool.Pool
	q      *sqlc.Queries
	marker moderationprojection.DeliveredUpdate
}

func NewQueue(pool *pgxpool.Pool) Queue { return Queue{pool: pool, q: sqlc.New(pool)} }

func NewProjectionQueue(pool *pgxpool.Pool, marker moderationprojection.DeliveredUpdate) Queue {
	queue := NewQueue(pool)
	queue.marker = marker
	return queue
}

func (s Queue) Work(caseOps func(pgx.Tx) casecontract.OutboxDeliveryOperations) application.Work[job.Delivery] {
	return func(ctx context.Context, run func(context.Context, job.Delivery) error) error {
		return unitofwork.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
			return run(ctx, Delivery{q: sqlc.New(tx), OutboxDeliveryOperations: caseOps(tx)})
		})
	}
}

const moderationProjectionPrefix = `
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
		`

func moderationStatement(marker moderationprojection.DeliveredUpdate) (string, error) {
	update, err := marker.DeliveredUpdateSQL()
	if err != nil {
		return "", err
	}
	return moderationProjectionPrefix + update, nil
}

func (s Queue) Moderation(ctx context.Context, limit int) (int, error) {
	statement, err := moderationStatement(s.marker)
	if err != nil {
		return 0, err
	}
	tag, err := s.pool.Exec(ctx, statement, limit)
	return int(tag.RowsAffected()), err
}

type Delivery struct {
	casecontract.OutboxDeliveryOperations
	q *sqlc.Queries
}

func (s Delivery) Event(ctx context.Context, item job.Lease) (job.Event, error) {
	event, found, err := s.ReadFencedCaseJob(ctx, casecontract.CaseJobFence{
		JobID: item.ID, EventID: item.EventID, LeaseToken: item.LeaseToken,
	})
	if err != nil {
		return job.Event{}, err
	}
	if !found {
		return job.Event{}, job.ErrLeaseLost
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
