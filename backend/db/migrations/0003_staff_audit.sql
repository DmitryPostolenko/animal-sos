ALTER TABLE public.identity_challenges
    ADD COLUMN purpose text NOT NULL DEFAULT 'mobile' CHECK (purpose IN ('mobile', 'staff'));

DROP INDEX public.identity_challenges_one_live_email;
CREATE UNIQUE INDEX identity_challenges_one_live_email
    ON public.identity_challenges (purpose, email_key)
    WHERE consumed_at IS NULL AND invalidated_at IS NULL;

CREATE TABLE public.staff_grants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES public.identity_accounts (id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('admin', 'moderator')),
    region_id uuid REFERENCES public.service_regions (id),
    assigned_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    revoked_at timestamptz,
    CHECK ((role = 'moderator') = (region_id IS NOT NULL))
);

CREATE UNIQUE INDEX staff_grants_active_scope
    ON public.staff_grants (account_id, role, region_id) NULLS NOT DISTINCT
    WHERE revoked_at IS NULL;

CREATE TABLE public.staff_bootstrap (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton)
);

CREATE TABLE public.staff_pending (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_digest bytea NOT NULL UNIQUE CHECK (octet_length(token_digest) = 32),
    challenge_id uuid REFERENCES public.identity_challenges (id) ON DELETE CASCADE,
    account_id uuid REFERENCES public.identity_accounts (id) ON DELETE CASCADE,
    stage text NOT NULL CHECK (stage IN ('email', 'mfa')),
    expires_at timestamptz NOT NULL,
    attempts smallint NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
    encrypted_secret bytea,
    recovery_digests bytea[],
    CHECK (
        (stage = 'email' AND challenge_id IS NOT NULL AND account_id IS NULL AND encrypted_secret IS NULL)
        OR (stage = 'mfa' AND challenge_id IS NULL AND account_id IS NOT NULL)
    ),
    CHECK ((encrypted_secret IS NULL) = (recovery_digests IS NULL))
);

CREATE INDEX staff_pending_account ON public.staff_pending (account_id);
CREATE INDEX staff_pending_expiry ON public.staff_pending (expires_at);

CREATE TABLE public.staff_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES public.identity_accounts (id) ON DELETE CASCADE,
    token_digest bytea NOT NULL UNIQUE CHECK (octet_length(token_digest) = 32),
    expires_at timestamptz NOT NULL,
    step_up_until timestamptz,
    revoked_at timestamptz,
    CHECK (step_up_until IS NULL OR (step_up_until <= expires_at AND revoked_at IS NULL))
);

CREATE INDEX staff_sessions_account ON public.staff_sessions (account_id);
CREATE INDEX staff_sessions_expiry ON public.staff_sessions (expires_at);

CREATE TABLE public.staff_factors (
    account_id uuid PRIMARY KEY REFERENCES public.identity_accounts (id) ON DELETE CASCADE,
    encrypted_secret bytea NOT NULL,
    last_counter bigint NOT NULL CHECK (last_counter >= 0),
    recovery_digests bytea[] NOT NULL
);

CREATE TABLE public.staff_role_requests (
    actor_id uuid NOT NULL REFERENCES public.identity_accounts (id) ON DELETE CASCADE,
    action text NOT NULL CHECK (action IN ('grant_role', 'revoke_role')),
    key_digest bytea NOT NULL CHECK (octet_length(key_digest) = 32),
    command_digest bytea NOT NULL CHECK (octet_length(command_digest) = 32),
    grant_id uuid NOT NULL REFERENCES public.staff_grants (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL DEFAULT (statement_timestamp() + interval '24 hours'),
    PRIMARY KEY (actor_id, action, key_digest)
);

CREATE INDEX staff_role_requests_expiry ON public.staff_role_requests (expires_at);

CREATE TABLE public.staff_audit_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id uuid,
    action text NOT NULL CHECK (action IN (
        'sign_in', 'sign_out', 'mfa_enroll', 'step_up', 'grant_role', 'revoke_role',
        'read_private', 'deny_access', 'change_status', 'change_assignment', 'moderate',
        'change_config', 'requeue', 'resolve_task', 'request_deletion', 'send_reply',
        'send_reminder', 'warn_account'
    )),
    target_type text NOT NULL CHECK (target_type IN (
        'staff_session', 'staff_grant', 'case', 'message', 'media', 'user', 'responder',
        'report', 'region', 'contact', 'job', 'operator_task', 'deletion', 'config'
    )),
    target_id uuid,
    region_id uuid,
    reason text CHECK (char_length(reason) BETWEEN 1 AND 500),
    request_id uuid NOT NULL DEFAULT gen_random_uuid(),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp()
);

CREATE INDEX staff_audit_events_page ON public.staff_audit_events (created_at DESC, id DESC);
CREATE INDEX staff_audit_events_region_page ON public.staff_audit_events (region_id, created_at DESC, id DESC);

CREATE FUNCTION public.staff_revoke_inactive_account() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.staff_sessions
    SET revoked_at = statement_timestamp(), step_up_until = NULL
    WHERE account_id = NEW.id AND revoked_at IS NULL;

    DELETE FROM public.staff_pending WHERE account_id = NEW.id;

    RETURN NEW;
END;
$$;

CREATE TRIGGER staff_revoke_inactive_account
AFTER UPDATE OF status ON public.identity_accounts
FOR EACH ROW
WHEN (OLD.status IS DISTINCT FROM NEW.status AND NEW.status <> 'active')
EXECUTE FUNCTION public.staff_revoke_inactive_account();
