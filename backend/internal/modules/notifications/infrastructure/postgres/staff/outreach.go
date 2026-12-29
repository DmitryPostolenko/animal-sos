package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Current(ctx context.Context, id value.ID) ([]contract.ParticipantChannel, error) {
	rows, err := s.tx.Query(ctx, `SELECT r.task_id,r.role,n.id,coalesce(n.type,''),n.created_at,n.outreach_reply
        FROM public.current_outreach_recipients r
        LEFT JOIN public.in_app_notifications n ON n.case_id=r.case_id AND n.outreach_task_id=r.task_id AND n.event_id=r.event_id
            AND n.assignment_id=r.assignment_id AND n.recipient_id=r.recipient_id
        WHERE r.case_id=$1 ORDER BY r.role`, pgtype.UUID(id))
	if err != nil {
		return nil, dbtx.Result(err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (contract.ParticipantChannel, error) {
		var c contract.ParticipantChannel
		var sent pgtype.Timestamptz
		err := row.Scan((*pgtype.UUID)(&c.TaskID), &c.Recipient, (*pgtype.UUID)(&c.NoticeID), &c.Kind, &sent, &c.Reply)
		c.CreatedAt = sent.Time.UTC()
		return c, err
	})
}

// Staff already holds the case and region. Serialize with independent task
// resolution before evaluating the current audience in a fresh statement.
func (s Store) Post(ctx context.Context, p contract.CasePrompt) (contract.PromptReceipt, error) {
	var receipt contract.PromptReceipt
	task, id := pgtype.UUID(p.TaskID), pgtype.UUID(p.CaseID)
	var live bool
	if err := s.tx.QueryRow(ctx, `SELECT true FROM public.operator_tasks
        WHERE id=$1 AND case_id=$2 AND kind='stalled' AND resolved_at IS NULL FOR SHARE`, task, id).Scan(&live); err != nil {
		return receipt, dbtx.Result(err)
	}
	const audience = ` FROM public.current_outreach_recipients r
        WHERE r.task_id=$1 AND r.case_id=$2 AND r.role=$3`
	if p.ReplayID.Valid {
		err := s.tx.QueryRow(ctx, `SELECT n.id,n.created_at FROM public.in_app_notifications n
            WHERE n.id=$5 AND n.type=$4 AND n.outreach_task_id=$1 AND n.case_id=$2 AND EXISTS (SELECT 1`+audience+`
                AND r.recipient_id=n.recipient_id AND r.assignment_id=n.assignment_id AND r.event_id=n.event_id)`,
			task, id, p.Recipient, p.Kind, pgtype.UUID(p.ReplayID)).Scan((*pgtype.UUID)(&receipt.ID), &receipt.CreatedAt)
		receipt.CreatedAt = receipt.CreatedAt.UTC()
		return receipt, dbtx.Result(err)
	}
	// A missing channel yields no row. A current channel already used by
	// either template yields one row without a new receipt.
	var posted pgtype.Timestamptz
	err := s.tx.QueryRow(ctx, `WITH channel AS (
            SELECT r.event_id,r.recipient_id,r.case_id,r.assignment_id,r.task_id`+audience+`
        ), posted AS (
            INSERT INTO public.in_app_notifications
                (event_id,recipient_id,case_id,assignment_id,outreach_task_id,type)
            SELECT event_id,recipient_id,case_id,assignment_id,task_id,$4 FROM channel
            ON CONFLICT DO NOTHING RETURNING id,created_at
        ) SELECT posted.id,posted.created_at FROM channel LEFT JOIN posted ON true`,
		task, id, p.Recipient, p.Kind).Scan((*pgtype.UUID)(&receipt.ID), &posted)
	receipt.CreatedAt = posted.Time.UTC()
	return receipt, dbtx.Result(err)
}
