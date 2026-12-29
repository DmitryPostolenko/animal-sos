ALTER TABLE public.staff_directory_requests
    DROP CONSTRAINT staff_directory_requests_operation_check,
    ADD CONSTRAINT staff_directory_requests_operation_check CHECK (
        operation IN ('create_region', 'update_region', 'create_contact', 'update_contact', 'remove_contact', 'review_responder',
            'case_assign', 'case_release', 'case_progress', 'case_complete', 'case_cancel', 'case_reopen', 'case_merge',
            'resolve_task', 'requeue_job', 'decide_report', 'decide_appeal', 'reply_report',
            'moderate_case', 'moderate_media', 'moderate_message', 'moderate_account', 'warn_account',
            'delete_account', 'delete_case', 'case_remind', 'case_contact')
    );

-- Both templates share the original (event_id, recipient_id, channel) key.
-- Bind even the reporter's prompt to the assignment it concerns.
ALTER TABLE public.in_app_notifications
    ADD COLUMN outreach_task_id uuid REFERENCES public.operator_tasks(id) ON DELETE CASCADE,
    ADD COLUMN outreach_reply text,
    DROP CONSTRAINT in_app_notifications_type_check,
    ADD CONSTRAINT in_app_notifications_type_check CHECK (type IN (
        'eligible_case_opened', 'eligible_case_reopened', 'responder_assigned', 'case_message_received',
        'case_location_changed', 'case_status_changed', 'responder_released', 'no_candidates',
        'no_response', 'responder_verification_decided', 'report_reply', 'account_warning',
        'operator_reminder', 'operator_contact'
    )),
    ADD CONSTRAINT in_app_notifications_outreach_fields CHECK (
        (type IN ('operator_reminder', 'operator_contact')) = (outreach_task_id IS NOT NULL)
        AND (outreach_task_id IS NULL OR assignment_id IS NOT NULL)
        AND (outreach_reply IS NULL OR (outreach_task_id IS NOT NULL AND outreach_reply IN ('still_active', 'need_help')))
    );
CREATE UNIQUE INDEX in_app_notifications_outreach_recipient
    ON public.in_app_notifications (outreach_task_id, recipient_id) WHERE outreach_task_id IS NOT NULL;

DROP TRIGGER enqueue_notification_push ON public.in_app_notifications;
CREATE TRIGGER enqueue_notification_push AFTER INSERT ON public.in_app_notifications
FOR EACH ROW WHEN (NEW.outreach_task_id IS NULL AND NEW.type NOT IN ('no_candidates', 'no_response', 'report_reply', 'account_warning'))
EXECUTE FUNCTION public.enqueue_notification_push();

-- The worker writes the incident and its staff-only event together under
-- the case lock. Assignment eligibility does not require availability.
CREATE VIEW public.current_outreach_recipients AS
WITH incident AS NOT MATERIALIZED (
    SELECT t.id AS task_id, c.id AS case_id, a.id AS assignment_id, c.author_id, a.responder_id, e.id AS event_id
    FROM public.operator_tasks t
    JOIN public.cases c ON c.id = t.case_id AND c.region_id = t.region_id
        AND c.version = t.activity_version AND c.dispatch_generation = t.dispatch_generation
    JOIN public.service_regions r ON r.id = c.region_id AND r.enabled
    JOIN public.identity_accounts reporter ON reporter.id = c.author_id AND reporter.status = 'active'
    JOIN public.case_assignments a ON a.case_id = c.id AND a.ended_at IS NULL
    JOIN LATERAL (
        SELECT v.id FROM public.case_events v WHERE v.case_id = c.id AND v.type = 'stalled'
        ORDER BY v.sequence DESC LIMIT 1
    ) e ON true
    WHERE t.kind = 'stalled' AND t.resolved_at IS NULL
        AND c.status IN ('accepted', 'in_progress') AND c.visibility <> 'hidden' AND c.closed_at IS NULL
        AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
)
SELECT i.task_id, i.case_id, i.assignment_id, i.author_id AS recipient_id, 'reporter'::text AS role, i.event_id
FROM incident i
UNION ALL
SELECT i.task_id, i.case_id, i.assignment_id, i.responder_id AS recipient_id, 'current_assignee'::text AS role, i.event_id
FROM incident i
WHERE EXISTS (
    SELECT 1 FROM public.responder_case_matches m
    WHERE m.case_id = i.case_id AND m.responder_id = i.responder_id
    OFFSET 0
);

CREATE VIEW public.current_outreach_notifications AS
SELECT n.id, n.type, n.created_at, n.read_at, n.recipient_id, n.channel, n.case_id, n.outreach_reply
FROM public.in_app_notifications n
WHERE n.outreach_task_id IS NOT NULL AND EXISTS (
    SELECT 1 FROM public.current_outreach_recipients p
    WHERE p.task_id = n.outreach_task_id AND p.case_id = n.case_id AND p.assignment_id = n.assignment_id
        AND p.recipient_id = n.recipient_id AND p.event_id = n.event_id
    OFFSET 0
);

-- Preserve the 0022 projection for legacy readers and live_push_job_grants.
-- Outreach is excluded even if a push job is inserted outside the trigger.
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
LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.id = n.assignment_id
WHERE n.outreach_task_id IS NULL;

CREATE VIEW public.mobile_inbox_notifications AS
SELECT n.id, n.type, n.created_at, n.read_at, n.recipient_id, n.channel, n.origin_case_id, n.case_id,
    n.report_id, n.report_reply_key, n.account_warning_key, NULL::text AS outreach_reply, false AS outreach
FROM public.in_app_notification_projections n
UNION ALL
SELECT n.id, n.type, n.created_at, n.read_at, n.recipient_id, n.channel, n.case_id AS origin_case_id, n.case_id,
    NULL::uuid AS report_id, NULL::text AS report_reply_key, NULL::text AS account_warning_key, n.outreach_reply, true AS outreach
FROM public.current_outreach_notifications n;
