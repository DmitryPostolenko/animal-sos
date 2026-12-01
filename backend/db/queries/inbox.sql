-- name: ReadInAppNotificationPage :many
SELECT n.id, n.type, n.created_at, n.read_at, n.case_id, n.report_id, n.report_reply_key, n.account_warning_key
FROM public.in_app_notification_projections n
WHERE n.recipient_id = sqlc.arg(recipient_id)::uuid AND n.channel = 'in_app'
    AND (sqlc.narg(before_time)::timestamptz IS NULL
        OR (n.created_at, n.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY n.created_at DESC, n.id DESC
LIMIT sqlc.arg(page_size);

-- name: ReadInAppNotification :one
SELECT n.id, n.type, n.created_at, n.read_at, n.case_id, n.report_id, n.report_reply_key, n.account_warning_key,
    coalesce(stale.status, '')::text AS eligibility_case_status
FROM public.in_app_notification_projections n
LEFT JOIN LATERAL (
    SELECT c.status FROM public.cases c
    WHERE sqlc.arg(include_case_status)::boolean AND n.case_id IS NULL
        AND n.type IN ('eligible_case_opened', 'eligible_case_reopened')
        AND c.id = n.origin_case_id AND c.visibility = 'listed'
        AND c.status IN ('accepted', 'in_progress', 'completed', 'cancelled')
        AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
        AND (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '7 days')
        AND EXISTS (
            SELECT 1 FROM public.responder_case_matches m
            WHERE m.case_id = c.id AND m.responder_id = n.recipient_id AND m.available
            OFFSET 0
        )
) stale ON true
WHERE n.id = sqlc.arg(id)::uuid AND n.recipient_id = sqlc.arg(recipient_id)::uuid
    AND n.channel = 'in_app' AND (n.origin_case_id IS NULL OR n.case_id IS NOT NULL OR stale.status IS NOT NULL);

-- name: MarkInAppNotificationRead :execrows
UPDATE public.in_app_notifications
SET read_at = coalesce(read_at, greatest(clock_timestamp(), created_at))
WHERE recipient_id = sqlc.arg(recipient_id)::uuid AND id = sqlc.arg(id)::uuid AND channel = 'in_app';

-- name: RecordResponderDecisionNotice :exec
INSERT INTO public.in_app_notifications (event_id, recipient_id, type, created_at)
VALUES (sqlc.arg(review_id)::uuid, sqlc.arg(recipient_id)::uuid,
        'responder_verification_decided', sqlc.arg(created_at)::timestamptz)
ON CONFLICT (event_id, recipient_id, channel) DO NOTHING;
