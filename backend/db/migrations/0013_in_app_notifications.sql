ALTER TABLE public.outbox_jobs
    ADD COLUMN lease_token uuid,
    ADD COLUMN dispatch_generation integer CHECK (dispatch_generation > 0);

-- Only the newest dispatch of a still-open case can represent its current
-- generation when upgrading from a queue that did not record generations.
WITH latest_dispatch AS (
    SELECT DISTINCT ON (e.case_id) j.id, c.dispatch_generation
    FROM public.outbox_jobs j
    JOIN public.case_events e ON e.id = j.event_id
    JOIN public.cases c ON c.id = e.case_id
    WHERE j.kind = 'evaluate_case_dispatch' AND c.status = 'open'
    ORDER BY e.case_id, e.sequence DESC
)
UPDATE public.outbox_jobs j
SET dispatch_generation = d.dispatch_generation
FROM latest_dispatch d
WHERE j.id = d.id;

UPDATE public.outbox_jobs
SET status = 'superseded', lease_until = NULL, last_error_code = 'DISPATCH_SUPERSEDED'
WHERE kind = 'evaluate_case_dispatch' AND dispatch_generation IS NULL AND status IN ('pending', 'leased');

-- Before assignment-linked events, the assignment and event shared the same
-- transaction clock. An ambiguous legacy event cannot prove a private grant.
WITH inferred_assignment AS (
    SELECT e.id AS event_id, (array_agg(a.id))[1] AS assignment_id
    FROM public.case_events e
    JOIN public.outbox_jobs j ON j.event_id = e.id AND j.status IN ('pending', 'leased')
    JOIN public.case_assignments a ON a.case_id = e.case_id
        AND ((j.kind = 'case_assigned' AND e.type = 'assigned' AND a.started_at = e.created_at)
          OR (j.kind = 'case_assignment_released' AND e.type = 'assignment_released' AND a.ended_at = e.created_at))
    WHERE e.assignment_id IS NULL
    GROUP BY e.id
    HAVING count(*) = 1
)
UPDATE public.case_events e SET assignment_id = i.assignment_id
FROM inferred_assignment i WHERE i.event_id = e.id;

UPDATE public.outbox_jobs SET lease_token = gen_random_uuid() WHERE status = 'leased';

ALTER TABLE public.outbox_jobs
    ADD CONSTRAINT outbox_jobs_lease_token_state CHECK ((status = 'leased') = (lease_token IS NOT NULL));
CREATE INDEX outbox_jobs_leases ON public.outbox_jobs (lease_until, id) WHERE status = 'leased';

CREATE TABLE public.in_app_notifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id uuid NOT NULL,
    recipient_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    channel text NOT NULL DEFAULT 'in_app' CHECK (channel = 'in_app'),
    type text NOT NULL CHECK (type IN (
        'eligible_case_opened', 'eligible_case_reopened', 'responder_assigned', 'case_message_received',
        'case_location_changed', 'case_status_changed', 'responder_released', 'no_candidates',
        'no_response', 'responder_verification_decided'
    )),
    case_id uuid,
    assignment_id uuid,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    read_at timestamptz,
    UNIQUE (event_id, recipient_id, channel),
    FOREIGN KEY (case_id, event_id) REFERENCES public.case_events(case_id, id) ON DELETE CASCADE,
    FOREIGN KEY (case_id, assignment_id) REFERENCES public.case_assignments(case_id, id) ON DELETE CASCADE,
    CHECK ((type = 'responder_verification_decided') = (case_id IS NULL)),
    CHECK (assignment_id IS NULL OR case_id IS NOT NULL),
    CHECK (type <> 'case_message_received' OR assignment_id IS NOT NULL),
    CHECK (read_at IS NULL OR read_at >= created_at)
);
CREATE INDEX in_app_notifications_recipient_page ON public.in_app_notifications (recipient_id, created_at DESC, id DESC);
CREATE INDEX in_app_notifications_case ON public.in_app_notifications (case_id) WHERE case_id IS NOT NULL;
