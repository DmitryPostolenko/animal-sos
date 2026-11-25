CREATE TABLE public.case_messages (
    id uuid PRIMARY KEY,
    case_id uuid NOT NULL REFERENCES public.cases(id) ON DELETE CASCADE,
    assignment_id uuid NOT NULL,
    event_id uuid NOT NULL UNIQUE,
    sender_id uuid NOT NULL REFERENCES public.identity_accounts(id),
    client_message_id uuid NOT NULL,
    command_digest bytea NOT NULL CHECK (octet_length(command_digest) = 32),
    plain_text text NOT NULL CHECK (char_length(plain_text) BETWEEN 1 AND 2000 AND btrim(plain_text) <> ''),
    sent_at timestamptz NOT NULL CHECK (isfinite(sent_at)),
    UNIQUE (case_id, id),
    UNIQUE (case_id, sender_id, client_message_id),
    FOREIGN KEY (case_id, assignment_id) REFERENCES public.case_assignments(case_id, id) ON DELETE CASCADE,
    FOREIGN KEY (case_id, event_id) REFERENCES public.case_events(case_id, id) ON DELETE CASCADE
);
CREATE INDEX case_messages_history ON public.case_messages (case_id, sent_at, id);
CREATE INDEX case_messages_assignment_history ON public.case_messages (case_id, assignment_id, sent_at, id);
CREATE INDEX case_messages_sender_clock ON public.case_messages (sender_id, sent_at);

ALTER TABLE public.idempotency_records
    ADD COLUMN message_id uuid,
    ADD CONSTRAINT idempotency_case_message_ref
        FOREIGN KEY (case_id, message_id) REFERENCES public.case_messages(case_id, id) ON DELETE CASCADE,
    ADD CONSTRAINT idempotency_case_message_required
        CHECK ((operation = 'case.message') = (message_id IS NOT NULL));
CREATE INDEX idempotency_records_message ON public.idempotency_records (case_id, message_id) WHERE message_id IS NOT NULL;

CREATE VIEW public.case_message_history AS
SELECT m.id, m.case_id, m.sender_id, m.plain_text, m.sent_at, m.assignment_id,
       a.responder_id IS NOT NULL AND NOT EXISTS (
           SELECT 1 FROM public.user_blocks b WHERE b.blocker_id = c.author_id AND b.blocked_user_id = a.responder_id
       ) AND NOT EXISTS (
           SELECT 1 FROM public.user_blocks b WHERE b.blocker_id = a.responder_id AND b.blocked_user_id = c.author_id
       ) AS reporter_visible
FROM public.case_messages m
JOIN public.cases c ON c.id = m.case_id
JOIN public.case_assignments a ON a.case_id = m.case_id AND a.id = m.assignment_id
WHERE c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days';
