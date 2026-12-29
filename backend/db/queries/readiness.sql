-- name: CheckReadiness :one
SELECT
    public.PostGIS_Lib_Version()::text AS postgis_version,
    count(*) = 0 AS schema_ready
FROM (
    SELECT id, name, polygon, enabled, timezone, operator_hours, locale, policy_config
    FROM public.service_regions
    LIMIT 0
) AS region_schema,
(
    SELECT id, email, locale, status FROM public.identity_accounts LIMIT 0
) AS identity_schema,
(
    SELECT id, token_digest, expires_at, step_up_until FROM public.staff_sessions LIMIT 0
) AS staff_schema,
(
    SELECT id, region_id, expires_at FROM public.regional_contacts LIMIT 0
) AS contact_schema,
(
    SELECT c.id, l.exact_position, d.description, d.reporter_phone, e.sequence, i.observation_id, j.event_id, f.user_id, o.private_note
    FROM public.cases c
    JOIN public.case_locations l ON l.case_id = c.id
    JOIN public.case_private_details d ON d.case_id = c.id
    JOIN public.case_events e ON e.case_id = c.id
    JOIN public.idempotency_records i ON i.case_id = c.id
    JOIN public.outbox_jobs j ON j.event_id = e.id
    JOIN public.case_follows f ON f.case_id = c.id
    JOIN public.case_observations o ON o.event_id = e.id
    LIMIT 0
) AS case_schema,
(
    SELECT p.user_id, p.area_center, p.ordinary_access, p.requested_area_id, r.reviewed_at, k.command_digest, b.blocked_user_id
    FROM public.responder_profiles p
    JOIN public.responder_reviews r ON r.responder_id = p.user_id
    JOIN public.responder_request_keys k ON k.account_id = p.user_id
    JOIN public.user_blocks b ON b.blocker_id = p.user_id
    LIMIT 0
) AS responder_schema,
(
    SELECT a.ended_at, a.share_reporter_phone, k.assignment_id, m.available
    FROM public.case_assignments a
    JOIN public.idempotency_records k ON k.assignment_id = a.id
    JOIN public.responder_case_matches m ON m.case_id = a.case_id
    LIMIT 0
) AS assignment_schema,
(
    SELECT c.closing_assignment_id, e.assignment_id, q.review_request_id, r.state
    FROM public.cases c
    JOIN public.case_events e ON e.case_id = c.id
    JOIN public.case_transition_requests q ON q.case_id = c.id
    JOIN public.case_review_requests r ON r.case_id = c.id
    LIMIT 0
) AS lifecycle_schema,
(
    SELECT m.id, m.assignment_id, m.sent_at, m.reporter_visible, k.message_id
    FROM public.case_message_history m
    JOIN public.idempotency_records k ON k.message_id = m.id AND k.case_id = m.case_id
    LIMIT 0
) AS message_schema,
(
    SELECT b.id, r.command_digest, r.block_id, r.affected_case_ids
    FROM public.user_blocks b
    JOIN public.user_block_requests r ON r.block_id = b.id
    LIMIT 0
) AS blocking_schema,
(
    SELECT n.recipient_id, n.read_at, n.outreach_task_id, n.outreach_reply,
        p.outreach, p.outreach_reply AS projected_reply, j.lease_token, j.dispatch_generation
    FROM public.in_app_notifications n
    JOIN public.mobile_inbox_notifications p ON p.id = n.id
    JOIN public.outbox_jobs j ON j.event_id = n.event_id
    LIMIT 0
) AS notification_schema,
(
    SELECT d.device_id, d.family_id, d.revision, j.device_revision, j.lease_token, j.expires_at
    FROM public.push_devices d
    JOIN public.outbound_push_jobs j ON j.device_binding_id = d.id
    LIMIT 0
) AS push_schema,
(
    SELECT t.kind, t.resolved_at, o.response_state, o.due_at
    FROM public.operator_tasks t
    JOIN public.case_response_observations o ON o.case_id = t.case_id
    LIMIT 0
) AS operator_schema,
(
    SELECT m.id, g.family_id, s.staff_session_id
    FROM public.case_media m
    JOIN public.mobile_media_grants g ON g.media_id = m.id
    JOIN public.staff_media_grants s ON s.media_id = m.id
    LIMIT 0
) AS media_schema,
(
    SELECT r.id, n.report_id, n.delivered_at, m.moderation_state
    FROM public.reports r
    JOIN public.moderation_notices n ON n.report_id = r.id
    JOIN public.case_messages m ON m.case_id = r.case_id
    LIMIT 0
) AS moderation_schema,
(
    SELECT id, account_id, case_id, cleanup_due_at, data_erased_at FROM public.deletion_jobs LIMIT 0
) AS deletion_schema,
(
    SELECT id, kind, target_id, mirrored_at FROM public.privacy_journal_entries LIMIT 0
) AS privacy_journal_schema;
