ALTER TABLE public.identity_accounts
    ADD COLUMN usage_intent text CHECK (usage_intent IN ('request_help', 'offer_help', 'both'));

ALTER TABLE public.responder_profiles
    ADD COLUMN ordinary_access boolean NOT NULL DEFAULT false,
    ALTER COLUMN display_name DROP NOT NULL,
    ALTER COLUMN verification_contact_type DROP NOT NULL,
    ALTER COLUMN verification_contact_value DROP NOT NULL,
    DROP CONSTRAINT responder_profiles_verification_status_check,
    DROP CONSTRAINT responder_profiles_requested_capabilities_check,
    ADD CONSTRAINT responder_profiles_verification_status_check
        CHECK (verification_status IN ('not_applied', 'pending_review', 'approved', 'rejected', 'suspended')),
    ADD CONSTRAINT responder_profiles_requested_capabilities_check CHECK (
        requested_capabilities <@ ARRAY['basic_assistance', 'transport', 'wildlife_handling', 'veterinary_care']
        AND ((verification_status = 'not_applied' AND cardinality(requested_capabilities) = 0)
            OR (verification_status <> 'not_applied' AND cardinality(requested_capabilities) BETWEEN 1 AND 16))
    ),
    ADD CHECK (verification_status <> 'not_applied' OR ordinary_access),
    ADD CHECK (ordinary_access OR verification_status <> 'pending_review' OR area_center IS NULL),
    ADD CHECK (NOT ordinary_access OR area_center IS NOT NULL),
    ADD CHECK (verification_status = 'not_applied' OR
        (display_name IS NOT NULL AND verification_contact_type IS NOT NULL AND verification_contact_value IS NOT NULL));

-- The original pending-review constraint was unnamed. Recreate it to allow
-- a pending specialist application to coexist with a working ordinary area.
DO $$
DECLARE constraint_name text;
BEGIN
    SELECT conname INTO STRICT constraint_name
    FROM pg_constraint
    WHERE conrelid = 'public.responder_profiles'::regclass
        AND pg_get_constraintdef(oid) LIKE '%area_center IS NULL%requested_area_id IS NOT NULL%';
    EXECUTE format('ALTER TABLE public.responder_profiles DROP CONSTRAINT %I', constraint_name);
END;
$$;
ALTER TABLE public.responder_profiles
    ADD CONSTRAINT responder_profiles_pending_area_check
        CHECK (verification_status <> 'pending_review' OR requested_area_id IS NOT NULL);

CREATE OR REPLACE VIEW public.responder_case_matches AS
SELECT p.user_id AS responder_id, c.id AS case_id, p.area_center, (p.availability = 'available') AS available
FROM public.responder_profiles p
JOIN public.identity_accounts actor ON actor.id = p.user_id AND actor.status = 'active'
JOIN public.service_regions r ON r.id = p.region_id
JOIN public.cases c ON c.region_id = r.id
JOIN public.identity_accounts reporter ON reporter.id = c.author_id AND reporter.status = 'active'
JOIN public.case_locations l ON l.case_id = c.id
WHERE r.enabled AND p.verification_status <> 'suspended'
    AND p.radius_m <= coalesce((r.policy_config->>'responder_radius_max_m')::integer, 50000)
    AND ST_Covers(r.polygon, p.area_center::geometry)
    AND c.author_id <> p.user_id AND c.visibility <> 'hidden'
    AND (
        (p.ordinary_access AND c.visibility = 'listed' AND c.animal_type IN ('dog', 'cat')
            AND c.situation IN ('injured', 'ill') AND c.urgency = 'standard'
            AND c.observations <@ ARRAY['visible_injury'])
        OR (p.verification_status = 'approved' AND c.animal_type = ANY(p.animal_types)
            AND CASE
                WHEN c.animal_type IN ('dog', 'cat') THEN 'basic_assistance' = ANY(p.approved_capabilities)
                WHEN c.animal_type IN ('bird', 'wild_mammal', 'reptile') THEN 'wildlife_handling' = ANY(p.approved_capabilities)
                ELSE false
            END)
    )
    AND ST_Covers(r.polygon, l.exact_position::geometry)
    AND ST_DWithin(l.exact_position, p.area_center, p.radius_m)
    AND NOT EXISTS (SELECT 1 FROM public.user_blocks b
        WHERE b.blocker_id = p.user_id AND b.blocked_user_id = c.author_id)
    AND NOT EXISTS (SELECT 1 FROM public.user_blocks b
        WHERE b.blocker_id = c.author_id AND b.blocked_user_id = p.user_id);

ALTER TABLE public.responder_request_keys
    DROP CONSTRAINT responder_request_keys_operation_check,
    ADD CHECK (operation IN ('apply', 'update_profile', 'pilot_onboarding'));
