ALTER TABLE public.cases
    ADD COLUMN chat_moderation_revision bigint NOT NULL DEFAULT 0 CHECK (chat_moderation_revision >= 0),
    ADD COLUMN moderation_state text NOT NULL DEFAULT 'normal'
        CHECK (moderation_state IN ('normal', 'restricted', 'hidden')),
    ADD CONSTRAINT case_moderation_visibility CHECK (
        moderation_state = 'normal' OR visibility = moderation_state
    );

ALTER TABLE public.case_messages
    ADD COLUMN moderation_state text NOT NULL DEFAULT 'visible'
        CHECK (moderation_state IN ('visible', 'hidden', 'removed')),
    ADD COLUMN moderated_at timestamptz;

-- Invalidate cached participant history in the same transaction as moderation.
CREATE FUNCTION public.revise_case_message_history() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.cases SET chat_moderation_revision = chat_moderation_revision + 1 WHERE id = NEW.case_id;
    RETURN NEW;
END
$$;
CREATE TRIGGER revise_case_message_history AFTER UPDATE OF moderation_state ON public.case_messages
FOR EACH ROW WHEN (OLD.moderation_state IS DISTINCT FROM NEW.moderation_state)
EXECUTE FUNCTION public.revise_case_message_history();

CREATE OR REPLACE VIEW public.case_message_history AS
SELECT m.id, m.case_id, m.sender_id, m.plain_text, m.sent_at, m.assignment_id,
       a.responder_id IS NOT NULL AND NOT EXISTS (
           SELECT 1 FROM public.user_blocks b WHERE b.blocker_id = c.author_id AND b.blocked_user_id = a.responder_id
       ) AND NOT EXISTS (
           SELECT 1 FROM public.user_blocks b WHERE b.blocker_id = a.responder_id AND b.blocked_user_id = c.author_id
       ) AS reporter_visible,
       m.moderation_state
FROM public.case_messages m
JOIN public.cases c ON c.id = m.case_id
JOIN public.case_assignments a ON a.case_id = m.case_id AND a.id = m.assignment_id
WHERE c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days';

ALTER TABLE public.identity_accounts
    ADD COLUMN created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    ADD COLUMN suspension_region_id uuid REFERENCES public.service_regions(id),
    ADD CONSTRAINT account_suspension_scope CHECK (status = 'suspended' OR suspension_region_id IS NULL);

-- Backfill the earliest known account activity for accounts that predate timestamps.
UPDATE public.identity_accounts account SET created_at = known.created_at
FROM (
    SELECT account_id, min(at) AS created_at FROM (
        SELECT account_id, accepted_at AS at FROM public.identity_document_acceptances
        UNION ALL
        SELECT account_id, assigned_at FROM public.staff_grants
    ) activity GROUP BY account_id
) known WHERE known.account_id = account.id;

ALTER TABLE public.operator_tasks
    DROP CONSTRAINT operator_tasks_kind_check,
    ADD CONSTRAINT operator_tasks_kind_check
        CHECK (kind IN ('no_candidates', 'no_response', 'stalled', 'assignment_handoff'));

CREATE OR REPLACE FUNCTION public.retire_case_operator_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.operator_tasks SET resolved_at = statement_timestamp()
    WHERE case_id = NEW.id AND resolved_at IS NULL AND (
        (kind = 'assignment_handoff' AND (NEW.closed_at IS NOT NULL
            OR (NEW.status IN ('accepted', 'in_progress') AND NEW.visibility <> 'hidden')))
        OR (kind <> 'assignment_handoff' AND (
            dispatch_generation <> NEW.dispatch_generation OR NEW.visibility = 'hidden'
            OR (kind IN ('no_candidates', 'no_response') AND NEW.status <> 'open')
            OR (kind = 'stalled' AND (NEW.status NOT IN ('accepted', 'in_progress') OR activity_version <> NEW.version))
        ))
    );
    RETURN NEW;
END
$$;

ALTER TABLE public.staff_directory_requests
    DROP CONSTRAINT staff_directory_requests_operation_check,
    ADD CONSTRAINT staff_directory_requests_operation_check CHECK (
        operation IN ('create_region', 'update_region', 'create_contact', 'update_contact', 'remove_contact', 'review_responder',
            'case_assign', 'case_release', 'case_progress', 'case_complete', 'case_cancel', 'case_reopen', 'case_merge',
            'resolve_task', 'requeue_job', 'decide_report', 'decide_appeal', 'reply_report',
            'moderate_case', 'moderate_media', 'moderate_message', 'moderate_account', 'warn_account')
    );

ALTER TABLE public.in_app_notifications
    ADD COLUMN report_id uuid REFERENCES public.reports(id) ON DELETE CASCADE,
    ADD COLUMN report_reply_key text,
    ADD COLUMN account_warning_key text,
    DROP CONSTRAINT in_app_notifications_type_check,
    DROP CONSTRAINT in_app_notifications_check,
    ADD CONSTRAINT in_app_notifications_type_check CHECK (type IN (
        'eligible_case_opened', 'eligible_case_reopened', 'responder_assigned', 'case_message_received',
        'case_location_changed', 'case_status_changed', 'responder_released', 'no_candidates',
        'no_response', 'responder_verification_decided', 'report_reply', 'account_warning'
    )),
    ADD CONSTRAINT in_app_notifications_case_scope CHECK (
        (type IN ('responder_verification_decided', 'report_reply', 'account_warning')) = (case_id IS NULL)
    ),
    ADD CONSTRAINT in_app_notifications_report_fields CHECK (
        (type = 'report_reply') = (report_id IS NOT NULL) AND
        (type = 'report_reply') = (report_reply_key IS NOT NULL) AND
        (report_reply_key IS NULL OR report_reply_key IN (
            'reports.received', 'reports.review_complete', 'reports.action_taken', 'reports.dismissed'))
    ),
    ADD CONSTRAINT in_app_notifications_warning_fields CHECK (
        (type = 'account_warning') = (account_warning_key IS NOT NULL) AND
        (account_warning_key IS NULL OR account_warning_key IN (
            'moderation.safety_warning', 'moderation.privacy_warning', 'moderation.conduct_warning'))
    );
CREATE INDEX in_app_notifications_report_idx ON public.in_app_notifications (report_id) WHERE report_id IS NOT NULL;

DROP TRIGGER enqueue_notification_push ON public.in_app_notifications;
CREATE TRIGGER enqueue_notification_push AFTER INSERT ON public.in_app_notifications
FOR EACH ROW WHEN (NEW.type NOT IN ('no_candidates', 'no_response', 'report_reply', 'account_warning'))
EXECUTE FUNCTION public.enqueue_notification_push();

CREATE OR REPLACE VIEW public.in_app_notification_projections AS
SELECT n.id, n.type, n.created_at, n.read_at, n.recipient_id, n.channel, n.case_id AS origin_case_id,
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
    END::uuid AS case_id,
    n.report_id, n.report_reply_key, n.account_warning_key
FROM public.in_app_notifications n
LEFT JOIN public.cases c ON c.id = n.case_id
LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.id = n.assignment_id;

CREATE OR REPLACE VIEW public.responder_case_matches AS
SELECT p.user_id AS responder_id, c.id AS case_id, p.area_center, (p.availability = 'available') AS available
FROM public.responder_profiles p
JOIN public.identity_accounts actor ON actor.id = p.user_id AND actor.status = 'active'
JOIN public.service_regions r ON r.id = p.region_id
JOIN public.cases c ON c.region_id = r.id
JOIN public.identity_accounts reporter ON reporter.id = c.author_id AND reporter.status = 'active'
JOIN public.case_locations l ON l.case_id = c.id
WHERE p.verification_status = 'approved' AND r.enabled
    AND p.radius_m <= coalesce((r.policy_config->>'responder_radius_max_m')::integer, 50000)
    AND ST_Covers(r.polygon, p.area_center::geometry)
    AND c.author_id <> p.user_id AND c.visibility <> 'hidden'
    AND c.animal_type = ANY(p.animal_types)
    AND CASE
        WHEN c.animal_type IN ('dog', 'cat') THEN 'basic_assistance' = ANY(p.approved_capabilities)
        WHEN c.animal_type IN ('bird', 'wild_mammal', 'reptile') THEN 'wildlife_handling' = ANY(p.approved_capabilities)
        ELSE false
    END
    AND ST_Covers(r.polygon, l.exact_position::geometry)
    AND ST_DWithin(l.exact_position, p.area_center, p.radius_m)
    AND NOT EXISTS (SELECT 1 FROM public.user_blocks b
        WHERE b.blocker_id = p.user_id AND b.blocked_user_id = c.author_id)
    AND NOT EXISTS (SELECT 1 FROM public.user_blocks b
        WHERE b.blocker_id = c.author_id AND b.blocked_user_id = p.user_id);

-- Materialize an unresolved handoff for prior block releases whose cases still
-- have no coordinator. Earlier assignment generations no longer need a task.
INSERT INTO public.operator_tasks (region_id, case_id, kind, dispatch_generation, due_at)
SELECT c.region_id, c.id, 'assignment_handoff', c.dispatch_generation, j.available_at
FROM public.outbox_jobs j
JOIN public.case_events e ON e.id = j.event_id
JOIN public.cases c ON c.id = e.case_id
WHERE j.kind = 'operator_case_blocked' AND c.status = 'open'
    AND NOT EXISTS (
        SELECT 1 FROM public.case_events newer
        WHERE newer.case_id = c.id AND newer.sequence > e.sequence
        AND newer.type IN ('assigned', 'assignment_released', 'reopened')
    )
ON CONFLICT (case_id, dispatch_generation, kind, activity_version) DO NOTHING;

UPDATE public.outbox_jobs SET status = 'done', lease_until = NULL, lease_token = NULL, last_error_code = NULL
WHERE kind = 'operator_case_blocked' AND status = 'pending';
