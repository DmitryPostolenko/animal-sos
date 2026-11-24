-- name: CheckReadiness :one
SELECT
    public.PostGIS_Lib_Version()::text AS postgis_version,
    count(*) = 0 AS schema_ready
FROM (
    SELECT id, name, polygon, enabled, timezone, operator_hours, locale, policy_config
    FROM public.service_regions
    LIMIT 0
) AS region_schema,
(
    SELECT id, email, locale, status, responder_verified FROM public.identity_accounts LIMIT 0
) AS identity_schema,
(
    SELECT id, token_digest, expires_at, step_up_until FROM public.staff_sessions LIMIT 0
) AS staff_schema,
(
    SELECT id, region_id, expires_at FROM public.regional_contacts LIMIT 0
) AS contact_schema;
