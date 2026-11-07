CREATE TABLE public.identity_accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email text NOT NULL UNIQUE,
    locale text NOT NULL,
    display_name text,
    status text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended', 'deletion_pending', 'deleted')),
    responder_verified boolean NOT NULL DEFAULT false
);

CREATE TABLE public.identity_challenges (
    id uuid PRIMARY KEY,
    email text NOT NULL,
    email_key bytea NOT NULL CHECK (octet_length(email_key) = 32),
    locale text NOT NULL,
    code_digest bytea NOT NULL CHECK (octet_length(code_digest) = 32),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    resend_after timestamptz NOT NULL,
    attempts smallint NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
    invalidated_at timestamptz,
    consumed_at timestamptz,
    CHECK (created_at < resend_after AND resend_after < expires_at)
);

CREATE UNIQUE INDEX identity_challenges_one_live_email
    ON public.identity_challenges (email_key)
    WHERE consumed_at IS NULL AND invalidated_at IS NULL;

CREATE INDEX identity_challenges_email_resend ON public.identity_challenges (email_key, resend_after DESC);
CREATE INDEX identity_challenges_expiry ON public.identity_challenges (expires_at);

CREATE TABLE public.identity_rate_events (
    scope_key bytea NOT NULL CHECK (octet_length(scope_key) = 32),
    created_at timestamptz NOT NULL
);

CREATE INDEX identity_rate_events_scope_time ON public.identity_rate_events (scope_key, created_at DESC);
CREATE INDEX identity_rate_events_expiry ON public.identity_rate_events (created_at);

CREATE TABLE public.identity_document_acceptances (
    account_id uuid NOT NULL REFERENCES public.identity_accounts (id) ON DELETE CASCADE,
    terms_version text NOT NULL,
    privacy_version text NOT NULL,
    accepted_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, terms_version, privacy_version)
);

CREATE TABLE public.identity_families (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES public.identity_accounts (id) ON DELETE CASCADE,
    device_id uuid,
    revoked_at timestamptz,
    CHECK (revoked_at IS NULL OR device_id IS NULL)
);

CREATE INDEX identity_families_account ON public.identity_families (account_id);

CREATE TABLE public.identity_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    family_id uuid NOT NULL REFERENCES public.identity_families (id) ON DELETE CASCADE,
    access_digest bytea NOT NULL UNIQUE CHECK (octet_length(access_digest) = 32),
    refresh_digest bytea NOT NULL UNIQUE CHECK (octet_length(refresh_digest) = 32),
    access_expires_at timestamptz NOT NULL,
    refresh_expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    attempt_digest bytea CHECK (octet_length(attempt_digest) = 32),
    CHECK ((consumed_at IS NULL) = (attempt_digest IS NULL)),
    CHECK (access_expires_at < refresh_expires_at),
    UNIQUE (family_id, id)
);

CREATE UNIQUE INDEX identity_sessions_one_current
    ON public.identity_sessions (family_id) WHERE consumed_at IS NULL;

CREATE INDEX identity_sessions_expiry ON public.identity_sessions (refresh_expires_at);

CREATE TABLE public.identity_refresh_replays (
    parent_id uuid PRIMARY KEY,
    child_id uuid NOT NULL UNIQUE,
    family_id uuid NOT NULL,
    attempt_digest bytea NOT NULL CHECK (octet_length(attempt_digest) = 32),
    ciphertext bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    FOREIGN KEY (family_id, parent_id) REFERENCES public.identity_sessions (family_id, id) ON DELETE CASCADE,
    FOREIGN KEY (family_id, child_id) REFERENCES public.identity_sessions (family_id, id) ON DELETE CASCADE,
    CHECK (child_id <> parent_id)
);

CREATE INDEX identity_refresh_replays_key ON public.identity_refresh_replays (family_id, attempt_digest, expires_at);
CREATE INDEX identity_refresh_replays_expiry ON public.identity_refresh_replays (expires_at);

CREATE FUNCTION public.identity_revoke_inactive_account() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.identity_families
    SET revoked_at = statement_timestamp(), device_id = NULL
    WHERE account_id = NEW.id AND revoked_at IS NULL;

    DELETE FROM public.identity_refresh_replays AS replay
    USING public.identity_families AS family
    WHERE family.id = replay.family_id AND family.account_id = NEW.id;

    RETURN NEW;
END;
$$;

CREATE TRIGGER identity_revoke_inactive_account
AFTER UPDATE OF status ON public.identity_accounts
FOR EACH ROW
WHEN (OLD.status IS DISTINCT FROM NEW.status AND NEW.status <> 'active')
EXECUTE FUNCTION public.identity_revoke_inactive_account();
