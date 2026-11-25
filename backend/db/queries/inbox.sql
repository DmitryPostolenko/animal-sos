-- name: ReadInAppNotificationPage :many
SELECT n.id, n.type, n.created_at, n.read_at, n.case_id, n.report_id, n.report_reply_key, n.account_warning_key
FROM public.in_app_notification_projections n
WHERE n.recipient_id = sqlc.arg(recipient_id)::uuid AND n.channel = 'in_app'
    AND (sqlc.narg(before_time)::timestamptz IS NULL
        OR (n.created_at, n.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY n.created_at DESC, n.id DESC
LIMIT sqlc.arg(page_size);

-- name: ReadInAppNotification :one
SELECT id, type, created_at, read_at, case_id, report_id, report_reply_key, account_warning_key
FROM public.in_app_notification_projections
WHERE id = sqlc.arg(id)::uuid AND recipient_id = sqlc.arg(recipient_id)::uuid
    AND channel = 'in_app' AND (origin_case_id IS NULL OR case_id IS NOT NULL);

-- name: MarkInAppNotificationRead :execrows
UPDATE public.in_app_notifications
SET read_at = coalesce(read_at, greatest(clock_timestamp(), created_at))
WHERE recipient_id = sqlc.arg(recipient_id)::uuid AND id = sqlc.arg(id)::uuid AND channel = 'in_app';

-- name: RecordResponderDecisionNotice :exec
INSERT INTO public.in_app_notifications (event_id, recipient_id, type, created_at)
VALUES (sqlc.arg(review_id)::uuid, sqlc.arg(recipient_id)::uuid,
        'responder_verification_decided', sqlc.arg(created_at)::timestamptz)
ON CONFLICT (event_id, recipient_id, channel) DO NOTHING;
