CREATE TABLE public.case_response_observations (
    case_id uuid PRIMARY KEY REFERENCES public.cases(id) ON DELETE CASCADE,
    dispatch_generation integer NOT NULL CHECK (dispatch_generation > 0),
    response_state text NOT NULL CHECK (response_state IN ('waiting_for_acceptance', 'no_candidates')),
    due_at timestamptz
);

CREATE TABLE public.operator_tasks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    region_id uuid NOT NULL REFERENCES public.service_regions(id),
    case_id uuid NOT NULL REFERENCES public.cases(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('no_candidates', 'no_response', 'stalled')),
    dispatch_generation integer NOT NULL CHECK (dispatch_generation > 0),
    activity_version bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    due_at timestamptz,
    resolved_at timestamptz,
    CHECK ((kind = 'stalled' AND activity_version > 0) OR (kind <> 'stalled' AND activity_version = 0)),
    UNIQUE (case_id, dispatch_generation, kind, activity_version)
);
CREATE INDEX operator_tasks_region_id ON public.operator_tasks (region_id, id);
CREATE INDEX operator_tasks_open_case ON public.operator_tasks (case_id) WHERE resolved_at IS NULL;

-- A resolved signal remains in history. A new dispatch cycle or new assigned
-- activity can raise a distinct signal after its own deadline.
CREATE FUNCTION public.retire_case_operator_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.operator_tasks SET resolved_at = statement_timestamp()
    WHERE case_id = NEW.id AND resolved_at IS NULL AND (
        dispatch_generation <> NEW.dispatch_generation OR NEW.visibility = 'hidden'
        OR (kind IN ('no_candidates', 'no_response') AND NEW.status <> 'open')
        OR (kind = 'stalled' AND (NEW.status NOT IN ('accepted', 'in_progress') OR activity_version <> NEW.version))
    );
    RETURN NEW;
END
$$;
CREATE TRIGGER retire_case_operator_tasks
AFTER UPDATE OF dispatch_generation, status, visibility, version ON public.cases
FOR EACH ROW EXECUTE FUNCTION public.retire_case_operator_tasks();

ALTER TABLE public.staff_directory_requests
    DROP CONSTRAINT staff_directory_requests_operation_check,
    ADD CONSTRAINT staff_directory_requests_operation_check CHECK (
        operation IN ('create_region', 'update_region', 'create_contact', 'update_contact', 'remove_contact', 'review_responder',
            'case_assign', 'case_release', 'case_progress', 'case_complete', 'case_cancel', 'case_reopen', 'case_merge',
            'resolve_task', 'requeue_job')
    );

DROP TRIGGER enqueue_notification_push ON public.in_app_notifications;
CREATE TRIGGER enqueue_notification_push AFTER INSERT ON public.in_app_notifications
FOR EACH ROW WHEN (NEW.type NOT IN ('no_candidates', 'no_response'))
EXECUTE FUNCTION public.enqueue_notification_push();

CREATE VIEW public.current_dispatch_jobs AS
SELECT j.id
FROM public.outbox_jobs j
JOIN public.case_events e ON e.id = j.event_id
JOIN public.cases c ON c.id = e.case_id AND c.dispatch_generation = j.dispatch_generation
JOIN public.service_regions r ON r.id = c.region_id AND r.enabled
JOIN public.case_locations l ON l.case_id = c.id
JOIN public.identity_accounts reporter ON reporter.id = c.author_id AND reporter.status = 'active'
WHERE j.kind IN ('evaluate_case_dispatch', 'evaluate_case_response')
    AND c.status = 'open' AND c.visibility = 'listed'
    AND ST_Covers(r.polygon, l.exact_position::geometry)
    AND NOT EXISTS (SELECT 1 FROM public.case_assignments a WHERE a.case_id = c.id AND a.ended_at IS NULL);

CREATE VIEW public.participant_job_audience AS
WITH event_scope AS NOT MATERIALIZED (
    SELECT j.id AS job_id, j.kind, e.id, e.actor_id, e.assignment_id, c.id AS case_id, c.author_id, a.responder_id,
        (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days') AS reporter_grant,
        (a.ended_at IS NULL AND c.status IN ('accepted', 'in_progress') AND EXISTS (
            SELECT 1 FROM public.responder_case_matches m WHERE m.case_id = c.id AND m.responder_id = a.responder_id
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

CREATE VIEW public.live_push_job_grants AS
SELECT j.id
FROM public.outbound_push_jobs j
JOIN public.in_app_notification_projections n ON n.id = j.notification_id
JOIN public.push_devices d ON d.id = j.device_binding_id AND d.account_id = n.recipient_id
JOIN public.identity_accounts u ON u.id = d.account_id AND u.status = 'active'
JOIN public.identity_families f ON f.id = d.family_id AND f.account_id = d.account_id
WHERE j.expires_at > clock_timestamp() AND n.type NOT IN ('no_candidates', 'no_response')
    AND d.revision = j.device_revision AND d.disabled_at IS NULL
    AND f.revoked_at IS NULL AND f.device_id = d.device_id
    AND EXISTS (SELECT 1 FROM public.identity_sessions s WHERE s.family_id = f.id
        AND s.consumed_at IS NULL AND s.refresh_expires_at > clock_timestamp())
    AND (n.origin_case_id IS NULL OR (n.case_id IS NOT NULL AND EXISTS (
        SELECT 1 FROM public.cases c JOIN public.identity_accounts reporter ON reporter.id = c.author_id
        WHERE c.id = n.case_id AND reporter.status = 'active')))
    AND (n.type NOT IN ('eligible_case_opened', 'eligible_case_reopened') OR EXISTS (
        SELECT 1 FROM public.responder_profiles p WHERE p.user_id = n.recipient_id AND p.new_case_push));
