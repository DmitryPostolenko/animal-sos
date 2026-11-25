ALTER TABLE public.identity_families
    ADD CONSTRAINT identity_families_account_id_key UNIQUE (account_id, id);

CREATE TABLE public.push_devices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL,
    family_id uuid NOT NULL,
    device_id uuid NOT NULL,
    platform text NOT NULL CHECK (platform IN ('android', 'ios')),
    locale text NOT NULL CHECK (char_length(locale) BETWEEN 2 AND 35),
    token_cipher bytea,
    token_digest bytea CHECK (octet_length(token_digest) = 32),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    disabled_at timestamptz,
    UNIQUE (account_id, device_id),
    FOREIGN KEY (account_id, family_id) REFERENCES public.identity_families(account_id, id) ON DELETE CASCADE,
    CHECK ((disabled_at IS NULL) = (token_cipher IS NOT NULL AND token_digest IS NOT NULL)),
    CHECK ((token_cipher IS NULL) = (token_digest IS NULL))
);
CREATE UNIQUE INDEX push_devices_active_token ON public.push_devices (token_digest) WHERE disabled_at IS NULL;
CREATE INDEX push_devices_active_account ON public.push_devices (account_id) WHERE disabled_at IS NULL;
CREATE INDEX push_devices_active_family ON public.push_devices (family_id) WHERE disabled_at IS NULL;

CREATE TABLE public.outbound_push_jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    notification_id uuid NOT NULL REFERENCES public.in_app_notifications(id) ON DELETE CASCADE,
    device_binding_id uuid NOT NULL REFERENCES public.push_devices(id) ON DELETE CASCADE,
    device_revision bigint NOT NULL CHECK (device_revision > 0),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'leased', 'done', 'failed', 'superseded')),
    available_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    expires_at timestamptz NOT NULL,
    lease_token uuid,
    lease_until timestamptz,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error_code text,
    UNIQUE (notification_id, device_binding_id),
    CHECK ((status = 'leased') = (lease_token IS NOT NULL AND lease_until IS NOT NULL)),
    CHECK ((lease_token IS NULL) = (lease_until IS NULL))
);
CREATE INDEX outbound_push_due ON public.outbound_push_jobs (available_at, id) WHERE status = 'pending';
CREATE INDEX outbound_push_leases ON public.outbound_push_jobs (lease_until, id) WHERE status = 'leased';
CREATE INDEX outbound_push_device ON public.outbound_push_jobs (device_binding_id);

CREATE FUNCTION public.revoke_family_push_devices() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.push_devices
    SET disabled_at = statement_timestamp(), updated_at = statement_timestamp(),
        token_cipher = NULL, token_digest = NULL, revision = revision + 1
    WHERE family_id = NEW.id AND disabled_at IS NULL;
    RETURN NEW;
END
$$;
CREATE TRIGGER revoke_family_push_devices
AFTER UPDATE OF revoked_at ON public.identity_families
FOR EACH ROW WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL)
EXECUTE FUNCTION public.revoke_family_push_devices();

CREATE FUNCTION public.enqueue_notification_push() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    cutoff timestamptz;
BEGIN
    SELECT created_at INTO cutoff FROM public.case_events WHERE id = NEW.event_id AND case_id = NEW.case_id;
    cutoff := coalesce(cutoff, NEW.created_at) + CASE
        WHEN NEW.type IN ('eligible_case_opened', 'eligible_case_reopened') THEN interval '15 minutes'
        WHEN NEW.type = 'case_message_received' THEN interval '10 minutes'
        ELSE interval '1 hour'
    END;
    IF cutoff <= statement_timestamp() THEN
        RETURN NEW;
    END IF;
    INSERT INTO public.outbound_push_jobs (notification_id, device_binding_id, device_revision, expires_at)
    SELECT NEW.id, d.id, d.revision, cutoff
    FROM public.push_devices d
    JOIN public.identity_families f ON f.id = d.family_id AND f.account_id = d.account_id
    WHERE d.account_id = NEW.recipient_id AND d.disabled_at IS NULL AND f.revoked_at IS NULL
      AND f.device_id = d.device_id
      AND (NEW.type NOT IN ('eligible_case_opened', 'eligible_case_reopened') OR EXISTS (
          SELECT 1 FROM public.responder_profiles p WHERE p.user_id = d.account_id AND p.new_case_push))
    ON CONFLICT (notification_id, device_binding_id) DO NOTHING;
    RETURN NEW;
END
$$;
CREATE TRIGGER enqueue_notification_push
AFTER INSERT ON public.in_app_notifications FOR EACH ROW EXECUTE FUNCTION public.enqueue_notification_push();

CREATE VIEW public.in_app_notification_projections AS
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
    END::uuid AS case_id
FROM public.in_app_notifications n
LEFT JOIN public.cases c ON c.id = n.case_id
LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.id = n.assignment_id;
