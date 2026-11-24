CREATE TABLE public.case_assignments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id uuid NOT NULL REFERENCES public.cases(id) ON DELETE CASCADE,
    responder_id uuid REFERENCES public.identity_accounts(id) ON DELETE SET NULL,
    started_at timestamptz NOT NULL,
    ended_at timestamptz,
    end_reason text CHECK (char_length(btrim(end_reason)) BETWEEN 1 AND 1000),
    share_reporter_phone boolean NOT NULL DEFAULT false,
    UNIQUE (case_id, id),
    CHECK ((ended_at IS NULL) = (end_reason IS NULL)),
    CHECK (ended_at IS NULL OR ended_at >= started_at),
    CHECK (ended_at IS NOT NULL OR responder_id IS NOT NULL),
    CHECK (ended_at IS NULL OR NOT share_reporter_phone)
);
CREATE UNIQUE INDEX case_assignments_one_active ON public.case_assignments (case_id) WHERE ended_at IS NULL;
CREATE INDEX case_assignments_active_responder ON public.case_assignments (responder_id, case_id) WHERE ended_at IS NULL;

ALTER TABLE public.idempotency_records
    ADD COLUMN assignment_id uuid,
    ADD CONSTRAINT idempotency_assignment_ref
        FOREIGN KEY (case_id, assignment_id) REFERENCES public.case_assignments(case_id, id) ON DELETE CASCADE,
    ADD CONSTRAINT idempotency_assignment_required
        CHECK ((operation IN ('case.claim', 'case.release')) = (assignment_id IS NOT NULL));
CREATE INDEX idempotency_records_assignment ON public.idempotency_records (case_id, assignment_id)
    WHERE assignment_id IS NOT NULL;

-- Availability is separate from an existing assignee's matching qualification.
CREATE VIEW public.responder_case_matches AS
SELECT p.user_id AS responder_id, c.id AS case_id, p.area_center, (p.availability = 'available') AS available
FROM public.responder_profiles p
JOIN public.identity_accounts actor ON actor.id = p.user_id AND actor.status = 'active'
JOIN public.service_regions r ON r.id = p.region_id
JOIN public.cases c ON c.region_id = r.id
JOIN public.case_locations l ON l.case_id = c.id
WHERE p.verification_status = 'approved' AND r.enabled
    AND p.radius_m <= coalesce((r.policy_config->>'responder_radius_max_m')::integer, 50000)
    AND ST_Covers(r.polygon, p.area_center::geometry)
    AND c.author_id <> p.user_id AND c.visibility <> 'hidden'
    AND c.animal_type = ANY(p.animal_types)
    AND CASE
        WHEN c.animal_type IN ('dog', 'cat') THEN 'basic_assistance' = ANY(p.approved_capabilities)
        WHEN c.animal_type IN ('bird', 'wild_mammal', 'reptile') THEN 'wildlife_handling' = ANY(p.approved_capabilities)
        ELSE false
    END
    AND ST_Covers(r.polygon, l.exact_position::geometry)
    AND ST_DWithin(l.exact_position, p.area_center, p.radius_m)
    AND NOT EXISTS (SELECT 1 FROM public.user_blocks b
        WHERE b.blocker_id = p.user_id AND b.blocked_user_id = c.author_id)
    AND NOT EXISTS (SELECT 1 FROM public.user_blocks b
        WHERE b.blocker_id = c.author_id AND b.blocked_user_id = p.user_id);
