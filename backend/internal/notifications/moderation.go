package notifications

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ProcessModerationNotices projects a bounded batch into the private inbox.
// The write and acknowledgement share one transaction and never send push.
func ProcessModerationNotices(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	tag, err := pool.Exec(ctx, `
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
		FROM pending WHERE n.id=pending.id`, workerBatchSize)
	return int(tag.RowsAffected()), err
}
