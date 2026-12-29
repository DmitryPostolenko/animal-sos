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
FOR UPDATE OF c FOR SHARE OF r;

-- name: ReadFencedNotification :one
SELECT j.kind, e.type AS event_type, e.case_id, e.created_at AS source_at,
       c.urgency, c.dispatch_generation, ro.due_at,
       (ro.case_id IS NOT NULL)::boolean AS evaluated,
       EXISTS (SELECT 1 FROM public.operator_tasks t WHERE t.case_id = c.id
           AND t.dispatch_generation = c.dispatch_generation AND t.kind IN ('no_candidates', 'no_response'))::boolean AS response_signaled,
       EXISTS (SELECT 1 FROM public.current_dispatch_jobs g WHERE g.id = j.id)::boolean AS current_dispatch
FROM public.outbox_jobs j
JOIN public.case_events e ON e.id = j.event_id
JOIN public.cases c ON c.id = e.case_id
LEFT JOIN public.case_response_observations ro ON ro.case_id = c.id AND ro.dispatch_generation = c.dispatch_generation
WHERE j.id = sqlc.arg(id)::uuid AND j.event_id = sqlc.arg(event_id)::uuid AND j.status = 'leased'
    AND j.lease_token = sqlc.arg(lease_token)::uuid AND j.lease_until > clock_timestamp()
FOR UPDATE OF j;

-- name: DeliverDispatchNotifications :one
WITH candidates AS MATERIALIZED (
    SELECT e.id, e.case_id, m.responder_id
    FROM public.case_events e
    JOIN public.responder_case_matches m ON m.case_id = e.case_id AND m.available
    WHERE e.id = sqlc.arg(event_id)::uuid AND m.case_id = sqlc.arg(case_id)::uuid
), delivered AS (
    INSERT INTO public.in_app_notifications (event_id, recipient_id, type, case_id)
    SELECT id, responder_id, sqlc.arg(notice_type)::text, case_id FROM candidates
    ON CONFLICT (event_id, recipient_id, channel) DO NOTHING
)
SELECT EXISTS (SELECT 1 FROM candidates)::boolean AS has_candidates;

-- name: DeliverParticipantNotifications :one
WITH audience AS (
    SELECT event_id, user_id, case_id, assignment_id FROM public.participant_job_audience
    WHERE job_id = sqlc.arg(job_id)::uuid
      AND (sqlc.arg(notice_type)::text <> 'case_message_received' OR EXISTS (
          SELECT 1 FROM public.case_messages m
          WHERE m.event_id = participant_job_audience.event_id AND m.moderation_state = 'visible'
      ))
), delivered AS (
    INSERT INTO public.in_app_notifications (event_id, recipient_id, type, case_id, assignment_id)
    SELECT event_id, user_id, sqlc.arg(notice_type)::text, case_id, assignment_id FROM audience
    ON CONFLICT (event_id, recipient_id, channel) DO NOTHING
)
SELECT EXISTS (SELECT 1 FROM audience)::boolean AS had_recipient;

-- name: FinishNotificationJob :execrows
UPDATE public.outbox_jobs j
SET status = sqlc.arg(outcome)::text, lease_until = NULL, lease_token = NULL,
    last_error_code = CASE
        WHEN sqlc.arg(outcome)::text = 'superseded' AND j.kind = 'evaluate_case_dispatch' AND EXISTS (
            SELECT 1 FROM public.case_events e
            JOIN public.cases c ON c.id = e.case_id AND c.dispatch_generation = j.dispatch_generation
            JOIN public.service_regions r ON r.id = c.region_id AND NOT r.enabled
            JOIN public.case_locations l ON l.case_id = c.id
            JOIN public.identity_accounts reporter ON reporter.id = c.author_id AND reporter.status = 'active'
            WHERE e.id = j.event_id AND c.status = 'open' AND c.visibility = 'listed'
                AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
                AND ST_Covers(r.polygon, l.exact_position::geometry)
                AND NOT EXISTS (SELECT 1 FROM public.case_assignments a WHERE a.case_id = c.id AND a.ended_at IS NULL)
        ) THEN 'DISPATCH_REGION_DISABLED'
        WHEN sqlc.arg(outcome)::text = 'superseded' THEN 'GRANT_OR_EVENT_STALE'
    END
WHERE j.id = sqlc.arg(id)::uuid AND j.status = 'leased'
    AND j.lease_token = sqlc.arg(lease_token)::uuid AND j.lease_until > clock_timestamp();

-- name: RetryNotificationJob :exec
UPDATE public.outbox_jobs
SET status = CASE WHEN attempts < sqlc.arg(max_attempts)::integer THEN 'pending' ELSE 'failed' END,
    available_at = clock_timestamp() + sqlc.arg(delay_ms)::integer * interval '1 millisecond',
    lease_until = NULL, lease_token = NULL,
    last_error_code = CASE WHEN attempts < sqlc.arg(max_attempts) THEN 'DELIVERY_FAILED' ELSE 'ATTEMPTS_EXHAUSTED' END
WHERE id = sqlc.arg(id)::uuid AND status = 'leased'
    AND lease_token = sqlc.arg(lease_token)::uuid AND lease_until > clock_timestamp();
