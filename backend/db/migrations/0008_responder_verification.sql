CREATE TABLE public.responder_profiles (
    user_id uuid PRIMARY KEY REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    region_id uuid NOT NULL REFERENCES public.service_regions(id),
    verification_status text NOT NULL CHECK (verification_status IN ('pending_review', 'approved', 'rejected', 'suspended')),
    display_name text NOT NULL CHECK (char_length(btrim(display_name)) BETWEEN 1 AND 80),
    organization_name text CHECK (char_length(btrim(organization_name)) BETWEEN 1 AND 120),
    verification_contact_type text NOT NULL CHECK (verification_contact_type IN ('email', 'phone')),
    verification_contact_value text NOT NULL CHECK (char_length(verification_contact_value) BETWEEN 1 AND 254),
    area_center geography(Point, 4326),
    radius_m integer CHECK (radius_m BETWEEN 1000 AND 50000),
    animal_types text[] NOT NULL CHECK (
        cardinality(animal_types) BETWEEN 1 AND 16 AND
        animal_types <@ ARRAY['dog', 'cat', 'bird', 'wild_mammal', 'reptile', 'other', 'unknown']
    ),
    requested_capabilities text[] NOT NULL CHECK (
        cardinality(requested_capabilities) BETWEEN 1 AND 16 AND
        requested_capabilities <@ ARRAY['basic_assistance', 'transport', 'wildlife_handling', 'veterinary_care']
    ),
    approved_capabilities text[] NOT NULL DEFAULT '{}' CHECK (approved_capabilities <@ requested_capabilities),
    availability text NOT NULL CHECK (availability IN ('available', 'paused')),
    new_case_push boolean NOT NULL DEFAULT true,
    requested_area_id uuid,
    requested_area_center geography(Point, 4326),
    requested_radius_m integer CHECK (requested_radius_m BETWEEN 1000 AND 50000),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CHECK ((area_center IS NULL) = (radius_m IS NULL)),
    CHECK ((requested_area_id IS NULL) = (requested_area_center IS NULL)
        AND (requested_area_id IS NULL) = (requested_radius_m IS NULL)),
    CHECK (verification_status <> 'approved' OR (area_center IS NOT NULL AND cardinality(approved_capabilities) > 0)),
    CHECK (verification_status <> 'pending_review' OR (area_center IS NULL AND requested_area_id IS NOT NULL))
);
CREATE INDEX responder_profiles_region_user ON public.responder_profiles (region_id, user_id);

CREATE TABLE public.responder_reviews (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    responder_id uuid NOT NULL REFERENCES public.responder_profiles(user_id) ON DELETE CASCADE,
    reviewer_id uuid REFERENCES public.identity_accounts(id) ON DELETE SET NULL,
    reason text NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
    outcome text NOT NULL CHECK (outcome IN ('approved', 'rejected', 'suspended')),
    approved_capabilities text[] NOT NULL,
    reviewed_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    CHECK (reviewer_id IS DISTINCT FROM responder_id)
);
CREATE INDEX responder_reviews_by_responder ON public.responder_reviews (responder_id, reviewed_at DESC, id);

CREATE TABLE public.responder_request_keys (
    account_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    operation text NOT NULL CHECK (operation IN ('apply', 'update_profile')),
    key_digest bytea NOT NULL CHECK (octet_length(key_digest) = 32),
    command_digest bytea NOT NULL CHECK (octet_length(command_digest) = 32),
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (account_id, operation, key_digest)
);
CREATE INDEX responder_request_keys_expiry ON public.responder_request_keys (expires_at);

CREATE TABLE public.user_blocks (
    blocker_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    blocked_user_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    PRIMARY KEY (blocker_id, blocked_user_id),
    CHECK (blocker_id <> blocked_user_id)
);
CREATE INDEX user_blocks_by_blocked_user ON public.user_blocks (blocked_user_id);

ALTER TABLE public.staff_directory_requests
    DROP CONSTRAINT staff_directory_requests_operation_check,
    ADD CONSTRAINT staff_directory_requests_operation_check CHECK (
        operation IN ('create_region', 'update_region', 'create_contact', 'update_contact', 'remove_contact', 'review_responder')
    );
