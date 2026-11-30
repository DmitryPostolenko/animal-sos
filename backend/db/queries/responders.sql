-- name: ReadResponderProfile :one
SELECT user_id, region_id, verification_status, ordinary_access, display_name, organization_name,
       verification_contact_type, verification_contact_value,
       coalesce(ST_X(area_center::geometry), 0)::double precision AS area_lon,
       coalesce(ST_Y(area_center::geometry), 0)::double precision AS area_lat,
       radius_m, animal_types, requested_capabilities, approved_capabilities, availability, new_case_push,
       requested_area_id,
       coalesce(ST_X(requested_area_center::geometry), 0)::double precision AS requested_lon,
       coalesce(ST_Y(requested_area_center::geometry), 0)::double precision AS requested_lat,
       requested_radius_m
FROM public.responder_profiles
WHERE user_id = $1;

-- name: LockResponderProfileStatus :one
SELECT region_id, verification_status, ordinary_access
FROM public.responder_profiles
WHERE user_id = $1
FOR UPDATE;

-- name: ValidateResponderArea :one
SELECT id FROM public.service_regions
WHERE id = sqlc.arg(region_id)::uuid AND enabled
    AND sqlc.arg(radius_m)::integer BETWEEN 1000 AND
        coalesce((policy_config->>'responder_radius_max_m')::integer, 50000)
    AND ST_Covers(polygon, ST_SetSRID(ST_MakePoint(sqlc.arg(lon)::double precision, sqlc.arg(lat)::double precision), 4326))
FOR SHARE;

-- name: SubmitResponderApplication :exec
INSERT INTO public.responder_profiles (
    user_id, region_id, verification_status, display_name, organization_name,
    verification_contact_type, verification_contact_value, animal_types, requested_capabilities,
    availability, requested_area_id, requested_area_center, requested_radius_m, created_at, updated_at
) VALUES (
    sqlc.arg(user_id), sqlc.arg(region_id), 'pending_review', sqlc.arg(display_name), sqlc.narg(organization_name),
    sqlc.arg(contact_type), sqlc.arg(contact_value), sqlc.arg(animal_types), sqlc.arg(capabilities),
    sqlc.arg(availability), gen_random_uuid(),
    ST_SetSRID(ST_MakePoint(sqlc.arg(lon)::double precision, sqlc.arg(lat)::double precision), 4326)::geography,
    sqlc.arg(radius_m), statement_timestamp(), statement_timestamp()
)
ON CONFLICT (user_id) DO UPDATE SET
    region_id = EXCLUDED.region_id,
    verification_status = 'pending_review',
    display_name = EXCLUDED.display_name,
    organization_name = EXCLUDED.organization_name,
    verification_contact_type = EXCLUDED.verification_contact_type,
    verification_contact_value = EXCLUDED.verification_contact_value,
    area_center = CASE WHEN responder_profiles.ordinary_access THEN responder_profiles.area_center END,
    radius_m = CASE WHEN responder_profiles.ordinary_access THEN responder_profiles.radius_m END,
    animal_types = EXCLUDED.animal_types,
    requested_capabilities = EXCLUDED.requested_capabilities,
    approved_capabilities = '{}',
    availability = EXCLUDED.availability,
    requested_area_id = EXCLUDED.requested_area_id,
    requested_area_center = EXCLUDED.requested_area_center,
    requested_radius_m = EXCLUDED.requested_radius_m,
    updated_at = EXCLUDED.updated_at
WHERE responder_profiles.verification_status IN ('not_applied', 'rejected');

-- name: UpdateResponderPreferences :exec
UPDATE public.responder_profiles
SET availability = coalesce(sqlc.narg(availability)::text, availability),
    new_case_push = coalesce(sqlc.narg(new_case_push)::boolean, new_case_push),
    requested_area_id = CASE WHEN sqlc.narg(radius_m)::integer IS NULL THEN requested_area_id ELSE gen_random_uuid() END,
    requested_area_center = CASE WHEN sqlc.narg(radius_m)::integer IS NULL THEN requested_area_center
        ELSE ST_SetSRID(ST_MakePoint(sqlc.narg(lon)::double precision, sqlc.narg(lat)::double precision), 4326)::geography END,
    requested_radius_m = coalesce(sqlc.narg(radius_m)::integer, requested_radius_m),
    updated_at = statement_timestamp()
WHERE user_id = sqlc.arg(user_id);

-- name: FindResponderRequest :one
SELECT command_digest FROM public.responder_request_keys
WHERE account_id = $1 AND operation = $2 AND key_digest = $3 AND expires_at > statement_timestamp();

-- name: RecordResponderRequest :exec
INSERT INTO public.responder_request_keys (account_id, operation, key_digest, command_digest, expires_at)
VALUES ($1, $2, $3, $4, statement_timestamp() + interval '24 hours')
ON CONFLICT (account_id, operation, key_digest) DO UPDATE SET
    command_digest = EXCLUDED.command_digest, expires_at = EXCLUDED.expires_at
WHERE responder_request_keys.expires_at <= statement_timestamp();

-- name: PruneResponderRequestKeys :exec
DELETE FROM public.responder_request_keys WHERE expires_at <= statement_timestamp();

-- name: EnrollOrdinaryResponder :exec
INSERT INTO public.responder_profiles (
    user_id, region_id, verification_status, ordinary_access, area_center, radius_m,
    animal_types, requested_capabilities, availability, created_at, updated_at
) VALUES (
    sqlc.arg(user_id), sqlc.arg(region_id), 'not_applied', true,
    ST_SetSRID(ST_MakePoint(sqlc.arg(lon)::double precision, sqlc.arg(lat)::double precision), 4326)::geography,
    sqlc.arg(radius_m), ARRAY['dog', 'cat'], '{}', sqlc.arg(availability),
    statement_timestamp(), statement_timestamp()
);

-- name: RecordPilotUsageIntent :exec
UPDATE public.identity_accounts SET usage_intent = sqlc.arg(usage_intent)::text
WHERE id = sqlc.arg(account_id);
