CREATE TABLE public.cases (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    author_id uuid NOT NULL REFERENCES public.identity_accounts(id),
    client_request_id uuid NOT NULL,
    create_digest bytea NOT NULL CHECK (octet_length(create_digest) = 32),
    ugc_rules_version text NOT NULL CHECK (char_length(ugc_rules_version) BETWEEN 1 AND 80),
    region_id uuid NOT NULL REFERENCES public.service_regions(id),
    related_case_id uuid REFERENCES public.cases(id) ON DELETE SET NULL,
    animal_type text NOT NULL CHECK (animal_type IN ('dog', 'cat', 'bird', 'wild_mammal', 'reptile', 'other', 'unknown')),
    situation text NOT NULL CHECK (situation IN ('injured', 'road_accident', 'ill', 'trapped', 'in_immediate_danger', 'suspected_cruelty', 'deceased', 'other', 'unknown')),
    observations text[] NOT NULL CHECK (
        cardinality(observations) <= 6 AND
        observations <@ ARRAY['not_moving', 'cannot_stand', 'near_traffic', 'trapped', 'visible_injury', 'unknown']
    ),
    urgency text NOT NULL CHECK (urgency IN ('unknown', 'standard', 'urgent')),
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'accepted', 'in_progress', 'completed', 'cancelled')),
    visibility text NOT NULL CHECK (visibility IN ('listed', 'restricted', 'hidden')),
    version bigint NOT NULL DEFAULT 1 CHECK (version BETWEEN 1 AND 9007199254740991),
    dispatch_generation integer NOT NULL DEFAULT 1 CHECK (dispatch_generation > 0),
    observed_at timestamptz NOT NULL CHECK (isfinite(observed_at)),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    closed_at timestamptz,
    outcome text CHECK (outcome IN ('assistance_provided', 'handed_over', 'not_found', 'resolved_without_intervention', 'deceased', 'other')),
    outcome_note text CHECK (char_length(outcome_note) BETWEEN 1 AND 1000),
    cancel_reason text CHECK (cancel_reason IN ('duplicate', 'mistake', 'withdrawn', 'policy_violation', 'other')),
    UNIQUE (author_id, client_request_id),
    CHECK (
        (status = 'completed' AND closed_at IS NOT NULL AND outcome IS NOT NULL AND cancel_reason IS NULL) OR
        (status = 'cancelled' AND closed_at IS NOT NULL AND outcome IS NULL AND cancel_reason IS NOT NULL) OR
        (status IN ('open', 'accepted', 'in_progress') AND closed_at IS NULL AND outcome IS NULL AND cancel_reason IS NULL)
    ),
    CHECK (outcome_note IS NULL OR status = 'completed'),
    CHECK (related_case_id IS DISTINCT FROM id)
);
CREATE INDEX cases_author_created ON public.cases (author_id, created_at DESC, id);
CREATE INDEX cases_status_updated ON public.cases (status, updated_at, id);
CREATE INDEX cases_related ON public.cases (related_case_id) WHERE related_case_id IS NOT NULL;

CREATE TABLE public.case_locations (
    case_id uuid PRIMARY KEY REFERENCES public.cases(id) ON DELETE CASCADE,
    exact_position geography(Point, 4326) NOT NULL,
    public_position geography(Point, 4326),
    source text NOT NULL CHECK (source IN ('gps', 'manual', 'address')),
    accuracy_m double precision CHECK (accuracy_m >= 0 AND accuracy_m < 'Infinity'::double precision),
    private_landmark text CHECK (char_length(private_landmark) <= 300),
    public_area text CHECK (char_length(public_area) BETWEEN 1 AND 120),
    updated_at timestamptz NOT NULL
);
CREATE INDEX case_locations_exact_gist ON public.case_locations USING gist (exact_position);
CREATE INDEX case_locations_public_gist ON public.case_locations USING gist (public_position) WHERE public_position IS NOT NULL;

CREATE TABLE public.case_private_details (
    case_id uuid PRIMARY KEY REFERENCES public.cases(id) ON DELETE CASCADE,
    description text CHECK (char_length(description) <= 2000),
    reporter_is_nearby boolean NOT NULL
);

CREATE TABLE public.case_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id uuid NOT NULL REFERENCES public.cases(id) ON DELETE CASCADE,
    sequence bigint NOT NULL CHECK (sequence > 0),
    type text NOT NULL CHECK (btrim(type) <> ''),
    actor_id uuid REFERENCES public.identity_accounts(id) ON DELETE SET NULL,
    visibility_class text NOT NULL CHECK (visibility_class IN ('public', 'participant', 'staff')),
    safe_payload jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(safe_payload) = 'object'),
    created_at timestamptz NOT NULL,
    UNIQUE (case_id, sequence)
);

CREATE TABLE public.idempotency_records (
    account_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    operation text NOT NULL CHECK (btrim(operation) <> ''),
    key_digest bytea NOT NULL CHECK (octet_length(key_digest) = 32),
    command_digest bytea NOT NULL CHECK (octet_length(command_digest) = 32),
    case_id uuid NOT NULL REFERENCES public.cases(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, operation, key_digest)
);
CREATE INDEX idempotency_records_expiry ON public.idempotency_records (expires_at);
CREATE INDEX idempotency_records_case ON public.idempotency_records (case_id);

CREATE TABLE public.outbox_jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id uuid NOT NULL REFERENCES public.case_events(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (btrim(kind) <> ''),
    dedup_key text NOT NULL UNIQUE CHECK (btrim(dedup_key) <> ''),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'leased', 'done', 'failed')),
    available_at timestamptz NOT NULL,
    lease_until timestamptz,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error_code text,
    CHECK ((status = 'leased') = (lease_until IS NOT NULL))
);
CREATE INDEX outbox_jobs_pending ON public.outbox_jobs (available_at, id) WHERE status = 'pending';
CREATE INDEX outbox_jobs_event ON public.outbox_jobs (event_id);
