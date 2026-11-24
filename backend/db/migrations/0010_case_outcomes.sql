ALTER TABLE public.cases
    ADD COLUMN duplicate_of_case_id uuid REFERENCES public.cases(id) ON DELETE SET NULL,
    ADD COLUMN closing_assignment_id uuid,
    ADD COLUMN closing_event_id uuid,
    ADD CONSTRAINT cases_distinct_duplicate CHECK (duplicate_of_case_id IS DISTINCT FROM id),
    ADD CONSTRAINT cases_closing_assignment
        FOREIGN KEY (id, closing_assignment_id) REFERENCES public.case_assignments(case_id, id),
    ADD CONSTRAINT cases_closing_event
        FOREIGN KEY (id, closing_event_id) REFERENCES public.case_events(case_id, id),
    ADD CONSTRAINT cases_closing_reference CHECK (
        (closing_assignment_id IS NULL AND closing_event_id IS NULL) OR
        (closed_at IS NOT NULL AND closing_event_id IS NOT NULL)
    );
CREATE INDEX cases_duplicate_of ON public.cases (duplicate_of_case_id)
    WHERE duplicate_of_case_id IS NOT NULL;

ALTER TABLE public.case_events
    ADD COLUMN assignment_id uuid,
    ADD COLUMN private_note text CHECK (char_length(btrim(private_note)) BETWEEN 1 AND 1000),
    ADD COLUMN outcome text CHECK (outcome IS NULL OR (type = 'completed' AND outcome IN
        ('assistance_provided', 'handed_over', 'not_found', 'resolved_without_intervention', 'deceased', 'other'))),
    ADD CONSTRAINT case_events_assignment_ref
        FOREIGN KEY (case_id, assignment_id) REFERENCES public.case_assignments(case_id, id);
CREATE UNIQUE INDEX case_assignment_single_milestone ON public.case_events (assignment_id, type)
    WHERE assignment_id IS NOT NULL AND type IN
        ('departed', 'arrived', 'animal_located', 'animal_secured', 'specialist_requested', 'handover_recorded');

CREATE TABLE public.case_review_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id uuid NOT NULL REFERENCES public.cases(id) ON DELETE CASCADE,
    reporter_id uuid NOT NULL REFERENCES public.identity_accounts(id),
    case_version bigint NOT NULL CHECK (case_version BETWEEN 1 AND 9007199254740991),
    type text NOT NULL CHECK (type IN ('cancel_requested', 'reopen_requested')),
    state text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'resolved')),
    reason text NOT NULL CHECK (btrim(reason) <> ''),
    note text CHECK (char_length(btrim(note)) BETWEEN 1 AND 1000),
    created_at timestamptz NOT NULL,
    UNIQUE (case_id, id),
    UNIQUE (case_id, case_version, type, reporter_id)
);

CREATE TABLE public.case_transition_requests (
    account_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    operation text NOT NULL CHECK (operation IN ('progress', 'complete', 'cancel', 'reopen_request')),
    key_digest bytea NOT NULL CHECK (octet_length(key_digest) = 32),
    command_digest bytea NOT NULL CHECK (octet_length(command_digest) = 32),
    case_id uuid NOT NULL REFERENCES public.cases(id) ON DELETE CASCADE,
    assignment_id uuid,
    review_request_id uuid,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, operation, key_digest),
    FOREIGN KEY (case_id, assignment_id) REFERENCES public.case_assignments(case_id, id) ON DELETE CASCADE,
    FOREIGN KEY (case_id, review_request_id) REFERENCES public.case_review_requests(case_id, id) ON DELETE CASCADE
);
CREATE INDEX case_transition_requests_expiry ON public.case_transition_requests (expires_at);
ALTER TABLE public.staff_directory_requests
    DROP CONSTRAINT staff_directory_requests_operation_check,
    ADD CONSTRAINT staff_directory_requests_operation_check CHECK (
        operation IN ('create_region', 'update_region', 'create_contact', 'update_contact', 'remove_contact', 'review_responder',
            'case_assign', 'case_release', 'case_progress', 'case_complete', 'case_cancel', 'case_reopen', 'case_merge')
    );
