ALTER TABLE public.cases ADD COLUMN deletion_requested_at timestamptz, ADD COLUMN private_data_erased_at timestamptz;
CREATE INDEX cases_private_retention ON public.cases (closed_at, id)
    WHERE closed_at IS NOT NULL AND private_data_erased_at IS NULL;

CREATE TABLE public.deletion_jobs (
    id uuid PRIMARY KEY,
    account_id uuid REFERENCES public.identity_accounts(id),
    case_id uuid REFERENCES public.cases(id),
    region_id uuid REFERENCES public.service_regions(id),
    status text NOT NULL DEFAULT 'requested' CHECK (status IN ('requested', 'processing', 'completed', 'failed')),
    requested_at timestamptz NOT NULL,
    cleanup_due_at timestamptz NOT NULL CHECK (cleanup_due_at > requested_at),
    available_at timestamptz NOT NULL,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    data_erased_at timestamptz,
    completed_at timestamptz,
    CONSTRAINT deletion_one_target CHECK ((account_id IS NULL) <> (case_id IS NULL)),
    CONSTRAINT deletion_completion CHECK ((status = 'completed') = (completed_at IS NOT NULL)),
    UNIQUE (account_id),
    UNIQUE (case_id)
);
CREATE INDEX deletion_jobs_due ON public.deletion_jobs (available_at, id)
    WHERE status IN ('requested', 'processing', 'failed');
CREATE INDEX deletion_jobs_region ON public.deletion_jobs (region_id, id);

CREATE TABLE public.deletion_job_objects (
    job_id uuid NOT NULL REFERENCES public.deletion_jobs(id) ON DELETE CASCADE,
    object_key text NOT NULL,
    PRIMARY KEY (job_id, object_key)
);

CREATE TABLE public.privacy_journal_entries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind text NOT NULL CHECK (kind IN ('delete_account', 'delete_case', 'revoke_mobile_family',
        'revoke_staff_session', 'revoke_staff_grant', 'disable_push_device', 'remove_regional_contact')),
    target_id uuid NOT NULL,
    job_id uuid,
    recorded_at timestamptz NOT NULL,
    mirrored_at timestamptz,
    CHECK ((kind IN ('delete_account', 'delete_case')) = (job_id IS NOT NULL)),
    UNIQUE (kind, target_id)
);
CREATE INDEX privacy_journal_unmirrored ON public.privacy_journal_entries (recorded_at, id)
    WHERE mirrored_at IS NULL;

CREATE FUNCTION public.record_privacy_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO public.privacy_journal_entries (kind, target_id, recorded_at)
    VALUES (TG_ARGV[0], NEW.id, clock_timestamp())
    ON CONFLICT (kind, target_id) DO NOTHING;
    RETURN NEW;
END
$$;

CREATE TRIGGER journal_mobile_family_revocation AFTER UPDATE OF revoked_at ON public.identity_families
FOR EACH ROW WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL)
EXECUTE FUNCTION public.record_privacy_revocation('revoke_mobile_family');

CREATE TRIGGER journal_staff_session_revocation AFTER UPDATE OF revoked_at ON public.staff_sessions
FOR EACH ROW WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL)
EXECUTE FUNCTION public.record_privacy_revocation('revoke_staff_session');

CREATE TRIGGER journal_staff_grant_revocation AFTER UPDATE OF revoked_at ON public.staff_grants
FOR EACH ROW WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL)
EXECUTE FUNCTION public.record_privacy_revocation('revoke_staff_grant');

CREATE TRIGGER journal_push_device_disabled AFTER UPDATE OF disabled_at ON public.push_devices
FOR EACH ROW WHEN (OLD.disabled_at IS NULL AND NEW.disabled_at IS NOT NULL)
EXECUTE FUNCTION public.record_privacy_revocation('disable_push_device');

ALTER TABLE public.operator_tasks
    DROP CONSTRAINT operator_tasks_kind_check,
    ADD CONSTRAINT operator_tasks_kind_check
        CHECK (kind IN ('no_candidates', 'no_response', 'stalled', 'assignment_handoff', 'account_deletion_review'));

ALTER TABLE public.staff_directory_requests
    DROP CONSTRAINT staff_directory_requests_operation_check,
    ADD CONSTRAINT staff_directory_requests_operation_check CHECK (
        operation IN ('create_region', 'update_region', 'create_contact', 'update_contact', 'remove_contact', 'review_responder',
            'case_assign', 'case_release', 'case_progress', 'case_complete', 'case_cancel', 'case_reopen', 'case_merge',
            'resolve_task', 'requeue_job', 'decide_report', 'decide_appeal', 'reply_report',
            'moderate_case', 'moderate_media', 'moderate_message', 'moderate_account', 'warn_account',
            'delete_account', 'delete_case')
    );

CREATE TRIGGER journal_regional_contact_removed AFTER UPDATE OF removed_at ON public.regional_contacts
FOR EACH ROW WHEN (OLD.removed_at IS NULL AND NEW.removed_at IS NOT NULL)
EXECUTE FUNCTION public.record_privacy_revocation('remove_regional_contact');

-- The object owner survives superseded upload and processing generations.
ALTER TABLE public.media_object_cleanup ADD COLUMN owner_id uuid, ADD COLUMN case_id uuid;
CREATE INDEX media_cleanup_owner ON public.media_object_cleanup(owner_id) WHERE owner_id IS NOT NULL;
CREATE INDEX media_cleanup_case ON public.media_object_cleanup(case_id) WHERE case_id IS NOT NULL;
UPDATE public.media_object_cleanup o SET owner_id = u.owner_id, case_id = u.case_id
FROM public.media_upload_sessions u WHERE o.object_key = u.quarantine_key;
UPDATE public.media_object_cleanup o SET owner_id = m.owner_id, case_id = m.case_id
FROM public.case_media m WHERE o.object_key IN (m.source_key, m.processed_key, m.preview_key,
    'processed/' || m.lease_token::text, 'preview/' || m.lease_token::text);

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
JOIN public.identity_accounts sender ON sender.id = m.sender_id AND sender.status NOT IN ('deletion_pending', 'deleted')
WHERE c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
    AND (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days');
