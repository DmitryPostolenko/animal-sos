-- name: ClaimNotificationJobs :many
WITH due AS (
    SELECT j.id
    FROM public.outbox_jobs j
    WHERE j.kind = ANY(sqlc.arg(kinds)::text[])
        AND ((j.status = 'pending' AND j.available_at <= statement_timestamp())
            OR (j.status = 'leased' AND j.lease_until <= statement_timestamp()))
    ORDER BY CASE WHEN j.status = 'leased' THEN j.lease_until ELSE j.available_at END, j.id
    LIMIT sqlc.arg(batch_size)::integer
    FOR UPDATE SKIP LOCKED
), claimed AS (
    UPDATE public.outbox_jobs j
    SET status = CASE WHEN j.attempts < sqlc.arg(max_attempts)::integer THEN 'leased' ELSE 'failed' END,
        lease_token = CASE WHEN j.attempts < sqlc.arg(max_attempts) THEN gen_random_uuid() END,
        lease_until = CASE WHEN j.attempts < sqlc.arg(max_attempts)
            THEN clock_timestamp() + sqlc.arg(lease_seconds)::integer * interval '1 second' END,
        last_error_code = CASE WHEN j.attempts >= sqlc.arg(max_attempts) THEN 'ATTEMPTS_EXHAUSTED' END,
        attempts = CASE WHEN j.attempts < sqlc.arg(max_attempts) THEN j.attempts + 1 ELSE j.attempts END
    FROM due WHERE j.id = due.id
    RETURNING j.id, j.event_id, j.lease_token, j.kind, j.attempts, j.status
)
SELECT id, event_id, lease_token, kind, attempts FROM claimed WHERE status = 'leased';

-- name: LockNotificationCase :one
SELECT c.id
FROM public.case_events e
JOIN public.cases c ON c.id = e.case_id
JOIN public.service_regions r ON r.id = c.region_id
WHERE e.id = sqlc.arg(event_id)::uuid
FOR SHARE OF c, r;

-- name: ReadFencedNotification :one
SELECT j.kind, e.type AS event_type,
       coalesce(c.status = 'open' AND c.visibility = 'listed' AND r.enabled
           AND reporter.status = 'active' AND c.dispatch_generation = j.dispatch_generation,
           false)::boolean AS current_dispatch
FROM public.outbox_jobs j
JOIN public.case_events e ON e.id = j.event_id
JOIN public.cases c ON c.id = e.case_id
JOIN public.service_regions r ON r.id = c.region_id
JOIN public.identity_accounts reporter ON reporter.id = c.author_id
WHERE j.id = sqlc.arg(id)::uuid AND j.event_id = sqlc.arg(event_id)::uuid AND j.status = 'leased'
    AND j.lease_token = sqlc.arg(lease_token)::uuid AND j.lease_until > clock_timestamp()
FOR UPDATE OF j;

-- name: DeliverDispatchNotifications :exec
INSERT INTO public.in_app_notifications (event_id, recipient_id, type, case_id)
SELECT e.id, m.responder_id, sqlc.arg(notice_type)::text, e.case_id
FROM public.case_events e
JOIN public.responder_case_matches m ON m.case_id = e.case_id AND m.available
WHERE e.id = sqlc.arg(event_id)::uuid
ON CONFLICT (event_id, recipient_id, channel) DO NOTHING;

-- name: DeliverParticipantNotifications :one
WITH event_scope AS (
    SELECT e.id, e.actor_id, e.assignment_id, c.id AS case_id, c.author_id, a.responder_id,
        (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days') AS reporter_grant,
        (a.ended_at IS NULL AND c.status IN ('accepted', 'in_progress') AND EXISTS (
            SELECT 1 FROM public.responder_case_matches m WHERE m.case_id = c.id AND m.responder_id = a.responder_id
        )) AS current_assignment,
        (c.closing_event_id = e.id AND c.status IN ('completed', 'cancelled')) AS current_closure,
        (c.closing_assignment_id = a.id AND c.visibility <> 'hidden'
            AND c.closed_at > statement_timestamp() - interval '7 days') AS closing_grant,
        (a.ended_at IS NOT NULL) AS released
    FROM public.case_events e
    JOIN public.cases c ON c.id = e.case_id
    JOIN public.identity_accounts reporter ON reporter.id = c.author_id AND reporter.status = 'active'
    LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.id = e.assignment_id
    WHERE e.id = sqlc.arg(event_id)::uuid
        AND NOT EXISTS (
            SELECT 1 FROM public.user_blocks b
            WHERE (b.blocker_id = c.author_id AND b.blocked_user_id = a.responder_id)
               OR (b.blocker_id = a.responder_id AND b.blocked_user_id = c.author_id)
        )
), recipients AS (
    SELECT s.*, s.author_id AS user_id, true AS is_reporter FROM event_scope s
    UNION ALL
    SELECT s.*, s.responder_id AS user_id, false AS is_reporter FROM event_scope s
), audience AS (
    SELECT s.id, s.user_id, s.case_id, s.assignment_id
    FROM recipients s
    JOIN public.identity_accounts u ON u.id = s.user_id AND u.status = 'active'
    WHERE (NOT s.is_reporter OR s.reporter_grant)
        AND s.user_id IS DISTINCT FROM s.actor_id
        AND CASE sqlc.arg(kind)::text
            WHEN 'case_assigned' THEN s.is_reporter AND s.current_assignment
            WHEN 'case_assignment_released' THEN s.is_reporter AND s.released
            WHEN 'case_message' THEN s.current_assignment AND s.actor_id IN (s.author_id, s.responder_id)
            WHEN 'case_progress' THEN s.current_assignment
            WHEN 'case_location_changed' THEN s.current_assignment
            WHEN 'case_updated' THEN s.current_assignment OR (s.is_reporter AND s.assignment_id IS NULL)
            WHEN 'case_completed' THEN s.current_closure AND (s.is_reporter OR s.closing_grant)
            WHEN 'case_cancelled' THEN s.current_closure AND (s.is_reporter OR s.closing_grant)
            ELSE false
        END
), delivered AS (
    INSERT INTO public.in_app_notifications (event_id, recipient_id, type, case_id, assignment_id)
    SELECT id, user_id, sqlc.arg(notice_type)::text, case_id, assignment_id FROM audience
    ON CONFLICT (event_id, recipient_id, channel) DO NOTHING
)
SELECT EXISTS (SELECT 1 FROM audience)::boolean AS had_recipient;

-- name: FinishNotificationJob :execrows
UPDATE public.outbox_jobs
SET status = sqlc.arg(outcome)::text, lease_until = NULL, lease_token = NULL,
    last_error_code = CASE WHEN sqlc.arg(outcome)::text = 'superseded' THEN 'GRANT_OR_EVENT_STALE' END
WHERE id = sqlc.arg(id)::uuid AND status = 'leased'
    AND lease_token = sqlc.arg(lease_token)::uuid AND lease_until > clock_timestamp();

-- name: RetryNotificationJob :exec
UPDATE public.outbox_jobs
SET status = CASE WHEN attempts < sqlc.arg(max_attempts)::integer THEN 'pending' ELSE 'failed' END,
    available_at = clock_timestamp() + sqlc.arg(delay_ms)::integer * interval '1 millisecond',
    lease_until = NULL, lease_token = NULL,
    last_error_code = CASE WHEN attempts < sqlc.arg(max_attempts) THEN 'DELIVERY_FAILED' ELSE 'ATTEMPTS_EXHAUSTED' END
WHERE id = sqlc.arg(id)::uuid AND status = 'leased'
    AND lease_token = sqlc.arg(lease_token)::uuid AND lease_until > clock_timestamp();
