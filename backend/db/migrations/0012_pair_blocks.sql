ALTER TABLE public.user_blocks
    ADD COLUMN id uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE;

CREATE TABLE public.user_block_requests (
    actor_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    operation text NOT NULL CHECK (operation IN ('block', 'unblock')),
    key_digest bytea NOT NULL CHECK (octet_length(key_digest) = 32),
    command_digest bytea NOT NULL CHECK (octet_length(command_digest) = 32),
    block_id uuid,
    affected_case_ids uuid[] NOT NULL DEFAULT '{}',
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (actor_id, operation, key_digest),
    CHECK ((operation = 'block') = (block_id IS NOT NULL)),
    CHECK (operation = 'block' OR cardinality(affected_case_ids) = 0)
);
CREATE INDEX user_block_requests_expiry ON public.user_block_requests (expires_at);

CREATE INDEX case_assignments_history_responder ON public.case_assignments (responder_id, case_id, ended_at);

ALTER TABLE public.outbox_jobs
    DROP CONSTRAINT outbox_jobs_status_check,
    ADD CONSTRAINT outbox_jobs_status_check CHECK (status IN ('pending', 'leased', 'done', 'failed', 'superseded'));
