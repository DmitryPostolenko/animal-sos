-- Foundation regions used an empty object to represent an unpublished schedule.
ALTER TABLE public.service_regions DROP CONSTRAINT service_regions_operator_hours_check;
UPDATE public.service_regions SET operator_hours = '[]'::jsonb WHERE operator_hours = '{}'::jsonb;
ALTER TABLE public.service_regions
    ALTER COLUMN operator_hours SET DEFAULT '[]'::jsonb,
    ADD CONSTRAINT service_regions_hours_array CHECK (jsonb_typeof(operator_hours) = 'array'),
    ADD CONSTRAINT service_regions_grid_policy CHECK (
        NOT policy_config ? 'public_grid_m' OR
        (jsonb_typeof(policy_config->'public_grid_m') = 'number' AND
         policy_config->>'public_grid_m' ~ '^[0-9]{3,4}$' AND
         (policy_config->>'public_grid_m')::numeric BETWEEN 250 AND 5000)
    ),
    ADD CONSTRAINT service_regions_radius_policy CHECK (
        NOT policy_config ? 'responder_radius_max_m' OR
        (jsonb_typeof(policy_config->'responder_radius_max_m') = 'number' AND
         policy_config->>'responder_radius_max_m' ~ '^[0-9]{4,5}$' AND
         (policy_config->>'responder_radius_max_m')::numeric BETWEEN 1000 AND 50000)
    );

CREATE TABLE public.regional_contacts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    region_id uuid NOT NULL REFERENCES public.service_regions(id),
    category text NOT NULL CHECK (category IN ('animal_assistance', 'transport', 'wildlife', 'veterinary_care', 'operator')),
    capabilities text[] NOT NULL CHECK (capabilities <@ ARRAY['basic_assistance', 'transport', 'wildlife_handling', 'veterinary_care']),
    organization_name text CHECK (char_length(btrim(organization_name)) BETWEEN 1 AND 120),
    name text CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    phone text CHECK (phone ~ '^\+[1-9][0-9]{6,14}$'),
    url text CHECK (url LIKE 'https://%' AND char_length(url) <= 2048),
    hours jsonb NOT NULL CHECK (jsonb_typeof(hours) = 'array'),
    verified_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    is_demo boolean NOT NULL DEFAULT false,
    removed_at timestamptz,
    CHECK (removed_at IS NOT NULL OR (coalesce(name, organization_name) IS NOT NULL AND coalesce(phone, url) IS NOT NULL)),
    CHECK (isfinite(verified_at) AND isfinite(expires_at) AND expires_at > verified_at)
);

CREATE INDEX regional_contacts_active_region
    ON public.regional_contacts (region_id, id) WHERE removed_at IS NULL;

CREATE TABLE public.staff_directory_requests (
    actor_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    operation text NOT NULL CHECK (operation IN ('create_region', 'update_region', 'create_contact', 'update_contact', 'remove_contact')),
    key_digest bytea NOT NULL CHECK (octet_length(key_digest) = 32),
    command_digest bytea NOT NULL CHECK (octet_length(command_digest) = 32),
    result_id uuid NOT NULL,
    expires_at timestamptz NOT NULL DEFAULT (statement_timestamp() + interval '24 hours'),
    PRIMARY KEY (actor_id, operation, key_digest)
);
CREATE INDEX staff_directory_requests_expiry ON public.staff_directory_requests (expires_at);

CREATE TABLE public.geocoding_limits (
    account_id uuid PRIMARY KEY REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    bucket_start timestamptz NOT NULL,
    request_count integer NOT NULL CHECK (request_count BETWEEN 1 AND 30)
);
CREATE INDEX geocoding_limits_expiry ON public.geocoding_limits (bucket_start);
