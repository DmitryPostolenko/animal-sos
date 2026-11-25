-- name: ReadInAppNotificationPage :many
SELECT n.id, n.type, n.created_at, n.read_at,
    CASE
        WHEN n.type IN ('eligible_case_opened', 'eligible_case_reopened') THEN
            CASE WHEN c.status = 'open' AND c.visibility = 'listed' AND EXISTS (
                SELECT 1 FROM public.responder_case_matches m
                WHERE m.case_id = c.id AND m.responder_id = n.recipient_id AND m.available
            ) AND EXISTS (
                SELECT 1 FROM public.outbox_jobs j
                WHERE j.event_id = n.event_id AND j.kind = 'evaluate_case_dispatch'
                    AND j.dispatch_generation = c.dispatch_generation
            ) THEN c.id END
        WHEN n.type = 'case_message_received' THEN
            CASE WHEN c.status IN ('accepted', 'in_progress') AND a.ended_at IS NULL
                AND n.recipient_id IN (c.author_id, a.responder_id) AND EXISTS (
                    SELECT 1 FROM public.responder_case_matches m
                    WHERE m.case_id = c.id AND m.responder_id = a.responder_id
                ) THEN c.id END
        WHEN c.author_id = n.recipient_id AND
            (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days') THEN c.id
        WHEN a.responder_id = n.recipient_id AND a.ended_at IS NULL
            AND c.status IN ('accepted', 'in_progress') AND EXISTS (
                SELECT 1 FROM public.responder_case_matches m
                WHERE m.case_id = c.id AND m.responder_id = a.responder_id
            ) THEN c.id
        WHEN c.closing_assignment_id = a.id AND a.responder_id = n.recipient_id AND c.visibility <> 'hidden'
            AND c.closed_at > statement_timestamp() - interval '7 days' AND NOT EXISTS (
                SELECT 1 FROM public.user_blocks b
                WHERE (b.blocker_id = c.author_id AND b.blocked_user_id = a.responder_id)
                   OR (b.blocker_id = a.responder_id AND b.blocked_user_id = c.author_id)
            ) THEN c.id
        ELSE NULL
    END::uuid AS case_id
FROM public.in_app_notifications n
LEFT JOIN public.cases c ON c.id = n.case_id
LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.id = n.assignment_id
WHERE n.recipient_id = sqlc.arg(recipient_id)::uuid AND n.channel = 'in_app'
    AND (sqlc.narg(before_time)::timestamptz IS NULL
        OR (n.created_at, n.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY n.created_at DESC, n.id DESC
LIMIT sqlc.arg(page_size);

-- name: MarkInAppNotificationRead :execrows
UPDATE public.in_app_notifications
SET read_at = coalesce(read_at, greatest(clock_timestamp(), created_at))
WHERE recipient_id = sqlc.arg(recipient_id)::uuid AND id = sqlc.arg(id)::uuid AND channel = 'in_app';

-- name: RecordResponderDecisionNotice :exec
INSERT INTO public.in_app_notifications (event_id, recipient_id, type, created_at)
VALUES (sqlc.arg(review_id)::uuid, sqlc.arg(recipient_id)::uuid,
        'responder_verification_decided', sqlc.arg(created_at)::timestamptz)
ON CONFLICT (event_id, recipient_id, channel) DO NOTHING;
