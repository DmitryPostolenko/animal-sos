CREATE TABLE public.media_upload_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id uuid NOT NULL REFERENCES public.cases(id) ON DELETE CASCADE,
    owner_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    create_key bytea NOT NULL CHECK (octet_length(create_key) = 32),
    command_digest bytea NOT NULL CHECK (octet_length(command_digest) = 32),
    content_type text NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png')),
    byte_size bigint NOT NULL CHECK (byte_size BETWEEN 1 AND 10485760),
    sensitivity text NOT NULL DEFAULT 'unknown' CHECK (sensitivity IN ('unknown','non_graphic','sensitive','extreme','prohibited')),
    suspected_cruelty boolean NOT NULL DEFAULT false,
    attached_id uuid UNIQUE,
    quarantine_key text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    expires_at timestamptz NOT NULL,
    UNIQUE (owner_id, create_key),
    UNIQUE (id, case_id, owner_id)
);
CREATE INDEX media_upload_case ON public.media_upload_sessions(case_id);
CREATE INDEX media_upload_owner_time ON public.media_upload_sessions(owner_id, created_at);

-- This row is the processing outbox. Attachment and queue insertion are one write.
CREATE TABLE public.case_media (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    upload_id uuid NOT NULL UNIQUE,
    case_id uuid NOT NULL,
    owner_id uuid NOT NULL,
    FOREIGN KEY (upload_id, case_id, owner_id) REFERENCES public.media_upload_sessions(id, case_id, owner_id) ON DELETE CASCADE,
    source_key text NOT NULL UNIQUE,
    processed_key text UNIQUE,
    preview_key text UNIQUE,
    processing_state text NOT NULL DEFAULT 'queued' CHECK (processing_state IN ('queued','processing','ready','failed','deleted')),
    moderation_state text NOT NULL DEFAULT 'pending' CHECK (moderation_state IN ('pending','allowed_restricted','blocked')),
    sensitivity text NOT NULL CHECK (sensitivity IN ('unknown','non_graphic','sensitive','extreme','prohibited')),
    available_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 4),
    lease_token uuid,
    lease_until timestamptz,
    CHECK ((lease_token IS NULL) = (lease_until IS NULL)),
    CHECK ((processing_state = 'processing') = (lease_token IS NOT NULL)),
    CHECK (processing_state <> 'ready' OR (processed_key IS NOT NULL AND preview_key IS NOT NULL))
);
CREATE INDEX case_media_case ON public.case_media(case_id);
CREATE INDEX media_processing_queue ON public.case_media(available_at, id) WHERE processing_state IN ('queued','processing');

CREATE TABLE public.media_completion_keys (
    owner_id uuid NOT NULL,
    key_digest bytea NOT NULL CHECK (octet_length(key_digest) = 32),
    upload_id uuid NOT NULL REFERENCES public.media_upload_sessions(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL DEFAULT statement_timestamp() + interval '24 hours',
    PRIMARY KEY (owner_id, key_digest)
);

-- Register before external writes. No foreign key: cleanup survives cascade and worker death.
CREATE TABLE public.media_object_cleanup (
    object_key text PRIMARY KEY,
    delete_after timestamptz NOT NULL,
    write_until timestamptz NOT NULL,
    sweep_until timestamptz,
    cleanup_token uuid
);
CREATE INDEX media_cleanup_due ON public.media_object_cleanup((greatest(delete_after, write_until)));

CREATE FUNCTION public.release_media_objects() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.media_object_cleanup SET delete_after = statement_timestamp()
    WHERE object_key IN (OLD.source_key, OLD.processed_key, OLD.preview_key);
    RETURN OLD;
END;
$$;
CREATE TRIGGER case_media_release_objects AFTER DELETE ON public.case_media
FOR EACH ROW EXECUTE FUNCTION public.release_media_objects();

-- Revoke the in-flight generation even if a moderator later reverses the block.
CREATE FUNCTION public.fence_media_work() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.moderation_state = 'blocked' AND NEW.processing_state IN ('queued','processing') THEN
        NEW.processing_state := 'failed';
    END IF;
    IF NEW.processing_state IN ('failed','deleted') THEN
        NEW.lease_token := NULL;
        NEW.lease_until := NULL;
        NEW.processed_key := NULL;
        NEW.preview_key := NULL;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER case_media_fence BEFORE UPDATE OF processing_state, moderation_state ON public.case_media
FOR EACH ROW EXECUTE FUNCTION public.fence_media_work();

CREATE FUNCTION public.expire_media_objects() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.processing_state IN ('failed','ready','deleted') OR NEW.moderation_state = 'blocked' THEN
        UPDATE public.media_object_cleanup SET delete_after = statement_timestamp() WHERE object_key = OLD.source_key;
    END IF;
    -- A moderation block revokes access to a ready photo. Its private derivatives
    -- remain available for a later authorized moderation decision until deletion.
    IF NEW.processing_state IN ('deleted','failed') THEN
        UPDATE public.media_object_cleanup SET delete_after = statement_timestamp()
        WHERE object_key IN (OLD.processed_key, OLD.preview_key);
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER case_media_expire_objects AFTER UPDATE OF processing_state, moderation_state ON public.case_media
FOR EACH ROW EXECUTE FUNCTION public.expire_media_objects();

-- A case can reopen or an account can be reinstated while an external write is
-- running. Invalidate unfinished work at the revocation, under the same lock.
CREATE FUNCTION public.revoke_case_uploads() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.media_upload_sessions SET expires_at = least(expires_at, clock_timestamp())
    WHERE case_id = NEW.id AND attached_id IS NULL;
    UPDATE public.case_media SET processing_state = 'failed'
    WHERE case_id = NEW.id AND processing_state IN ('queued','processing');
    RETURN NEW;
END;
$$;
CREATE TRIGGER revoke_case_uploads AFTER UPDATE OF closed_at, visibility, author_id ON public.cases
FOR EACH ROW WHEN ((OLD.closed_at IS NULL AND NEW.closed_at IS NOT NULL)
    OR (OLD.visibility <> 'hidden' AND NEW.visibility = 'hidden')
    OR OLD.author_id IS DISTINCT FROM NEW.author_id)
EXECUTE FUNCTION public.revoke_case_uploads();

CREATE FUNCTION public.revoke_account_uploads() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.media_upload_sessions SET expires_at = least(expires_at, clock_timestamp())
    WHERE owner_id = NEW.id AND attached_id IS NULL;
    UPDATE public.case_media SET processing_state = 'failed'
    WHERE owner_id = NEW.id AND processing_state IN ('queued','processing');
    RETURN NEW;
END;
$$;
CREATE TRIGGER revoke_account_uploads AFTER UPDATE OF status ON public.identity_accounts
FOR EACH ROW WHEN (OLD.status = 'active' AND NEW.status <> 'active')
EXECUTE FUNCTION public.revoke_account_uploads();
