-- Keep the eligibility checks correlated to the current inbox row.
-- Without OFFSET 0, PostgreSQL can hash all case/responder matches to
-- evaluate the CASE branches for a small page or a single notification.
CREATE OR REPLACE VIEW public.in_app_notification_projections AS
SELECT n.id, n.type, n.created_at, n.read_at, n.recipient_id, n.channel, n.case_id AS origin_case_id,
    CASE
        WHEN n.type IN ('eligible_case_opened', 'eligible_case_reopened') THEN
            CASE WHEN c.status = 'open' AND c.visibility = 'listed' AND EXISTS (
                SELECT 1 FROM public.responder_case_matches m
                WHERE m.case_id = c.id AND m.responder_id = n.recipient_id AND m.available
                OFFSET 0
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
                    OFFSET 0
                ) THEN c.id END
        WHEN c.author_id = n.recipient_id AND
            (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days') THEN c.id
        WHEN a.responder_id = n.recipient_id AND a.ended_at IS NULL
            AND c.status IN ('accepted', 'in_progress') AND EXISTS (
                SELECT 1 FROM public.responder_case_matches m
                WHERE m.case_id = c.id AND m.responder_id = a.responder_id
                OFFSET 0
            ) THEN c.id
        WHEN c.closing_assignment_id = a.id AND a.responder_id = n.recipient_id AND c.visibility <> 'hidden'
            AND c.closed_at > statement_timestamp() - interval '7 days' AND NOT EXISTS (
                SELECT 1 FROM public.user_blocks b
                WHERE (b.blocker_id = c.author_id AND b.blocked_user_id = a.responder_id)
                   OR (b.blocker_id = a.responder_id AND b.blocked_user_id = c.author_id)
            ) THEN c.id
        ELSE NULL
    END::uuid AS case_id,
    n.report_id, n.report_reply_key, n.account_warning_key
FROM public.in_app_notifications n
LEFT JOIN public.cases c ON c.id = n.case_id
LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.id = n.assignment_id;

-- Keep the worker's current-assignment check scoped to the job's case.
CREATE OR REPLACE VIEW public.participant_job_audience AS
WITH event_scope AS NOT MATERIALIZED (
    SELECT j.id AS job_id, j.kind, e.id, e.actor_id, e.assignment_id, c.id AS case_id, c.author_id, a.responder_id,
        (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days') AS reporter_grant,
        (a.ended_at IS NULL AND c.status IN ('accepted', 'in_progress') AND EXISTS (
            SELECT 1 FROM public.responder_case_matches m
            WHERE m.case_id = c.id AND m.responder_id = a.responder_id
            OFFSET 0
        )) AS current_assignment,
        (c.closing_event_id = e.id AND c.status IN ('completed', 'cancelled')) AS current_closure,
        (c.closing_assignment_id = a.id AND c.visibility <> 'hidden'
            AND c.closed_at > statement_timestamp() - interval '7 days') AS closing_grant,
        (a.ended_at IS NOT NULL) AS released
    FROM public.case_events e
    JOIN public.outbox_jobs j ON j.event_id = e.id
    JOIN public.cases c ON c.id = e.case_id
    JOIN public.identity_accounts reporter ON reporter.id = c.author_id AND reporter.status = 'active'
    LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.id = e.assignment_id
    WHERE NOT EXISTS (
        SELECT 1 FROM public.user_blocks b
        WHERE (b.blocker_id = c.author_id AND b.blocked_user_id = a.responder_id)
           OR (b.blocker_id = a.responder_id AND b.blocked_user_id = c.author_id)
    )
), recipients AS (
    SELECT e.*, e.author_id AS user_id, true AS is_reporter FROM event_scope e
    UNION ALL
    SELECT e.*, e.responder_id AS user_id, false AS is_reporter FROM event_scope e
)
SELECT s.job_id, s.id AS event_id, s.user_id, s.case_id, s.assignment_id
FROM recipients s
JOIN public.identity_accounts u ON u.id = s.user_id AND u.status = 'active'
WHERE (NOT s.is_reporter OR s.reporter_grant)
    AND s.user_id IS DISTINCT FROM s.actor_id
    AND CASE s.kind
        WHEN 'case_assigned' THEN s.is_reporter AND s.current_assignment
        WHEN 'case_assignment_released' THEN s.is_reporter AND s.released
        WHEN 'case_message' THEN s.current_assignment AND s.actor_id IN (s.author_id, s.responder_id)
        WHEN 'case_progress' THEN s.current_assignment
        WHEN 'case_location_changed' THEN s.current_assignment
        WHEN 'case_updated' THEN s.current_assignment OR (s.is_reporter AND s.assignment_id IS NULL)
        WHEN 'case_completed' THEN s.current_closure AND (s.is_reporter OR s.closing_grant)
        WHEN 'case_cancelled' THEN s.current_closure AND (s.is_reporter OR s.closing_grant)
        ELSE false
    END;
