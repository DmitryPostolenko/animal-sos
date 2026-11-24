CREATE TABLE public.case_follows (
    case_id uuid NOT NULL REFERENCES public.cases(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    source text NOT NULL CHECK (source IN ('direct', 'observation')),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (case_id, user_id)
);
CREATE INDEX case_follows_by_user ON public.case_follows (user_id, case_id);

ALTER TABLE public.case_events
    ADD CONSTRAINT case_events_case_id_id_key UNIQUE (case_id, id);

CREATE TABLE public.case_observations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id uuid NOT NULL,
    event_id uuid NOT NULL UNIQUE,
    author_id uuid REFERENCES public.identity_accounts(id) ON DELETE SET NULL,
    observations text[] NOT NULL CHECK (
        cardinality(observations) <= 6 AND
        observations <@ ARRAY['not_moving', 'cannot_stand', 'near_traffic', 'trapped', 'visible_injury', 'unknown']
    ),
    observed_at timestamptz NOT NULL CHECK (isfinite(observed_at)),
    private_note text CHECK (char_length(private_note) BETWEEN 1 AND 2000 AND btrim(private_note) <> ''),
    created_at timestamptz NOT NULL,
    CHECK (cardinality(observations) > 0 OR private_note IS NOT NULL),
    UNIQUE (case_id, id),
    FOREIGN KEY (case_id, event_id) REFERENCES public.case_events(case_id, id) ON DELETE CASCADE
);
CREATE INDEX case_observations_author ON public.case_observations (author_id);

ALTER TABLE public.idempotency_records
    ADD COLUMN observation_id uuid,
    ADD CONSTRAINT idempotency_observation_ref
        FOREIGN KEY (case_id, observation_id) REFERENCES public.case_observations(case_id, id) ON DELETE CASCADE,
    ADD CONSTRAINT idempotency_observation_required
        CHECK ((operation = 'case.observation') = (observation_id IS NOT NULL));
CREATE INDEX idempotency_records_observation ON public.idempotency_records (case_id, observation_id)
    WHERE observation_id IS NOT NULL;
