CREATE TABLE public.mobile_media_grants (
    family_id uuid NOT NULL REFERENCES public.identity_families(id) ON DELETE CASCADE,
    media_id uuid NOT NULL REFERENCES public.case_media(id) ON DELETE CASCADE,
    assignment_id uuid REFERENCES public.case_assignments(id) ON DELETE CASCADE,
    rendition text NOT NULL CHECK (rendition IN ('preview','processed')),
    warning_acknowledged boolean NOT NULL CHECK (warning_acknowledged),
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (family_id, media_id)
);
CREATE INDEX mobile_media_grants_expiry ON public.mobile_media_grants(expires_at);

CREATE TABLE public.staff_media_grants (
    token_digest bytea PRIMARY KEY CHECK (octet_length(token_digest) = 32),
    staff_session_id uuid NOT NULL REFERENCES public.staff_sessions(id) ON DELETE CASCADE,
    media_id uuid NOT NULL REFERENCES public.case_media(id) ON DELETE CASCADE,
    rendition text NOT NULL CHECK (rendition IN ('processed','original')),
    reason text NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz
);
CREATE INDEX staff_media_grants_session_expiry ON public.staff_media_grants(staff_session_id, expires_at);
CREATE INDEX staff_media_grants_expiry ON public.staff_media_grants(expires_at);

ALTER TABLE public.staff_audit_events
    DROP CONSTRAINT staff_audit_events_action_check,
    ADD CONSTRAINT staff_audit_events_action_check CHECK (action IN (
        'sign_in', 'sign_out', 'mfa_enroll', 'step_up', 'grant_role', 'revoke_role',
        'read_private', 'deny_access', 'change_status', 'change_assignment', 'moderate',
        'change_config', 'requeue', 'resolve_task', 'request_deletion', 'send_reply',
        'send_reminder', 'warn_account', 'grant_media_access'
    ));

-- The same decision powers placeholder discovery and opening an individual item.
-- No projection can turn an ended assignment into pre-acceptance media access.
CREATE FUNCTION public.mobile_case_media(actor uuid, target_case uuid)
RETURNS TABLE (
    id uuid, processing_state text, moderation_state text, sensitivity text,
    assignment_id uuid, warning_required boolean, stream_required boolean
) LANGUAGE sql STABLE AS $$
    SELECT m.id, m.processing_state, m.moderation_state, m.sensitivity, a.id,
        m.sensitivity <> 'non_graphic' OR u.suspected_cruelty,
        m.sensitivity IN ('unknown','extreme') OR u.suspected_cruelty
    FROM public.cases c
    JOIN public.case_media m ON m.case_id = c.id AND m.owner_id = c.author_id
    JOIN public.media_upload_sessions u ON u.id = m.upload_id AND u.attached_id = m.id
    JOIN public.identity_accounts reporter ON reporter.id = c.author_id AND reporter.status = 'active'
    JOIN public.identity_accounts viewer ON viewer.id = actor AND viewer.status = 'active'
    LEFT JOIN public.responder_case_matches eligible ON eligible.case_id = c.id AND eligible.responder_id = actor
    LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.responder_id = actor
        AND a.ended_at IS NULL AND c.status IN ('accepted','in_progress')
    WHERE c.id = target_case AND c.visibility <> 'hidden'
        AND m.processing_state <> 'deleted' AND m.moderation_state <> 'blocked' AND m.sensitivity <> 'prohibited'
        AND (
            (actor = c.author_id AND (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days'))
            OR (eligible.responder_id IS NOT NULL AND m.processing_state = 'ready'
                AND m.moderation_state = 'allowed_restricted' AND (
                    a.id IS NOT NULL
                    OR (eligible.available AND c.status = 'open' AND c.visibility = 'listed'
                        AND m.sensitivity IN ('non_graphic','sensitive') AND NOT u.suspected_cruelty
                        AND NOT EXISTS (SELECT 1 FROM public.case_assignments previous
                            WHERE previous.case_id = c.id AND previous.responder_id = actor))
                ))
        );
$$;

CREATE FUNCTION public.mobile_case_media_summary(actor uuid, target_case uuid, placeholders boolean)
RETURNS jsonb LANGUAGE sql STABLE AS $$
    SELECT coalesce(jsonb_agg(CASE WHEN placeholders THEN jsonb_build_object(
        'id', m.id, 'warning_required', m.warning_required
    ) ELSE jsonb_build_object(
        'id', m.id, 'processing_state', m.processing_state,
        'moderation_state', m.moderation_state, 'sensitivity', m.sensitivity
    ) END ORDER BY m.id), '[]'::jsonb)
    FROM public.mobile_case_media(actor, target_case) m;
$$;

-- Reopening a hidden case or re-allowing blocked content requires a fresh explicit grant.
CREATE FUNCTION public.invalidate_media_grants() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM public.mobile_media_grants WHERE media_id = NEW.id;
    DELETE FROM public.staff_media_grants WHERE media_id = NEW.id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER invalidate_media_grants AFTER UPDATE ON public.case_media
FOR EACH ROW WHEN (OLD.processing_state IS DISTINCT FROM NEW.processing_state
    OR OLD.sensitivity IS DISTINCT FROM NEW.sensitivity OR OLD.moderation_state IS DISTINCT FROM NEW.moderation_state
    OR OLD.processed_key IS DISTINCT FROM NEW.processed_key OR OLD.preview_key IS DISTINCT FROM NEW.preview_key)
EXECUTE FUNCTION public.invalidate_media_grants();

CREATE FUNCTION public.invalidate_case_media_grants() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM public.mobile_media_grants g USING public.case_media m WHERE m.case_id = NEW.id AND g.media_id = m.id;
    DELETE FROM public.staff_media_grants g USING public.case_media m WHERE m.case_id = NEW.id AND g.media_id = m.id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER invalidate_case_media_grants AFTER UPDATE ON public.cases
FOR EACH ROW WHEN ((OLD.visibility IS DISTINCT FROM NEW.visibility AND NEW.visibility = 'hidden')
    OR OLD.region_id IS DISTINCT FROM NEW.region_id OR OLD.author_id IS DISTINCT FROM NEW.author_id)
EXECUTE FUNCTION public.invalidate_case_media_grants();

CREATE FUNCTION public.invalidate_assignment_media_grants() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM public.mobile_media_grants WHERE assignment_id = NEW.id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER invalidate_assignment_media_grants AFTER UPDATE OF ended_at ON public.case_assignments
FOR EACH ROW WHEN (OLD.ended_at IS NULL AND NEW.ended_at IS NOT NULL)
EXECUTE FUNCTION public.invalidate_assignment_media_grants();
