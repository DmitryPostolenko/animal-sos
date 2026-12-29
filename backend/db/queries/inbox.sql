-- name: ReadInAppNotificationPage :many
SELECT n.id, n.type, n.created_at, n.read_at, n.case_id, n.report_id, n.report_reply_key, n.account_warning_key,
    coalesce(n.outreach_reply, '')::text AS outreach_reply
FROM public.mobile_inbox_notifications n
WHERE n.recipient_id = sqlc.arg(recipient_id)::uuid AND n.channel = 'in_app'
    AND (NOT n.outreach OR sqlc.arg(include_outreach)::boolean)
    AND (sqlc.narg(before_time)::timestamptz IS NULL
        OR (n.created_at, n.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY n.created_at DESC, n.id DESC
LIMIT sqlc.arg(page_size);

-- name: ReadInAppNotification :one
SELECT n.id, n.type, n.created_at, n.read_at, n.case_id, n.report_id, n.report_reply_key, n.account_warning_key,
    coalesce(n.outreach_reply, '')::text AS outreach_reply,
    coalesce(stale.status, '')::text AS eligibility_case_status
FROM public.mobile_inbox_notifications n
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
UPDATE public.in_app_notifications n
SET read_at = coalesce(read_at, greatest(clock_timestamp(), created_at))
WHERE n.recipient_id = sqlc.arg(recipient_id)::uuid AND n.id = sqlc.arg(id)::uuid AND n.channel = 'in_app'
    AND (n.outreach_task_id IS NULL OR EXISTS (SELECT 1 FROM public.current_outreach_notifications p WHERE p.id = n.id));

-- name: LockOutreachIncident :one
SELECT c.id FROM public.cases c
JOIN public.service_regions r ON r.id = c.region_id
JOIN public.operator_tasks t ON t.case_id = c.id
JOIN public.in_app_notifications n ON n.outreach_task_id = t.id AND n.case_id = c.id
WHERE n.recipient_id = sqlc.arg(recipient_id)::uuid AND n.id = sqlc.arg(id)::uuid
FOR SHARE OF c, r, t NOWAIT;

-- name: RecordOutreachReply :execrows
UPDATE public.in_app_notifications n
SET outreach_reply = sqlc.arg(reply)::text, read_at = coalesce(n.read_at, greatest(clock_timestamp(), n.created_at))
WHERE n.recipient_id = sqlc.arg(recipient_id)::uuid AND n.id = sqlc.arg(id)::uuid AND n.outreach_reply IS NULL
    AND EXISTS (SELECT 1 FROM public.current_outreach_notifications p WHERE p.id = n.id);

-- name: ReadCurrentOutreachReply :one
SELECT coalesce(n.outreach_reply, '')::text AS reply
FROM public.current_outreach_notifications n
WHERE n.recipient_id = sqlc.arg(recipient_id)::uuid AND n.id = sqlc.arg(id)::uuid;

-- name: RecordResponderDecisionNotice :exec
INSERT INTO public.in_app_notifications (event_id, recipient_id, type, created_at)
VALUES (sqlc.arg(review_id)::uuid, sqlc.arg(recipient_id)::uuid,
        'responder_verification_decided', sqlc.arg(created_at)::timestamptz)
ON CONFLICT (event_id, recipient_id, channel) DO NOTHING;
