-- name: ListEnabledRegionIDs :many
SELECT id FROM public.service_regions WHERE enabled ORDER BY id;

-- name: ListRegionalCoverage :many
SELECT id, name, public.ST_AsGeoJSON(polygon, 17)::text AS polygon, enabled, timezone, operator_hours, locale
FROM public.service_regions
WHERE (sqlc.narg(after_id)::uuid IS NULL OR id > sqlc.narg(after_id)::uuid)
ORDER BY id LIMIT sqlc.arg(page_size)::integer;

-- name: GetEnabledRegionBounds :one
SELECT public.ST_XMin(polygon)::double precision AS west, public.ST_YMin(polygon)::double precision AS south,
       public.ST_XMax(polygon)::double precision AS east, public.ST_YMax(polygon)::double precision AS north
FROM public.service_regions
WHERE id = sqlc.arg(region_id)::uuid AND enabled;

-- name: ResolveEnabledRegion :one
SELECT id FROM public.service_regions
WHERE enabled
  AND (sqlc.narg(region_id)::uuid IS NULL OR id = sqlc.narg(region_id)::uuid)
  AND public.ST_Covers(polygon, public.ST_SetSRID(public.ST_MakePoint(sqlc.arg(lon)::double precision, sqlc.arg(lat)::double precision), 4326))
ORDER BY id LIMIT 1
FOR SHARE;

-- name: IsWithinRegionRadius :one
WITH points AS (
    SELECT public.ST_SetSRID(public.ST_MakePoint(sqlc.arg(center_lon)::double precision, sqlc.arg(center_lat)::double precision), 4326) AS center,
           public.ST_SetSRID(public.ST_MakePoint(sqlc.arg(candidate_lon)::double precision, sqlc.arg(candidate_lat)::double precision), 4326) AS candidate
)
SELECT EXISTS (
    SELECT 1 FROM public.service_regions r, points
    WHERE r.id = sqlc.arg(region_id)::uuid AND r.enabled
      AND sqlc.arg(radius_m)::integer BETWEEN 1000 AND coalesce((r.policy_config->>'responder_radius_max_m')::integer, 50000)
      AND public.ST_Covers(r.polygon, points.center)
      AND public.ST_Covers(r.polygon, points.candidate)
      AND public.ST_DWithin(points.center::geography, points.candidate::geography, sqlc.arg(radius_m)::integer)
)::boolean;

-- name: ProjectRegionalPublicPoint :one
WITH source AS (
    SELECT polygon, coalesce((policy_config->>'public_grid_m')::integer, 500) AS grid_m,
           public.ST_SetSRID(public.ST_MakePoint(sqlc.arg(lon)::double precision, sqlc.arg(lat)::double precision), 4326) AS exact_point
    FROM public.service_regions
    WHERE id = sqlc.arg(region_id)::uuid AND enabled AND abs(sqlc.arg(lat)::double precision) <= 85
),
projected AS (
    SELECT polygon, public.ST_Transform(public.ST_SnapToGrid(public.ST_Transform(exact_point, 3857), grid_m), 4326) AS point
    FROM source WHERE public.ST_Covers(polygon, exact_point)
)
SELECT public.ST_X(point)::double precision AS lon, public.ST_Y(point)::double precision AS lat
FROM projected WHERE public.ST_Covers(polygon, point);

-- name: RegionExists :one
SELECT EXISTS (SELECT 1 FROM public.service_regions WHERE id = $1)::boolean;

-- name: ListPublishedContacts :many
SELECT id, region_id, category, capabilities, organization_name, coalesce(name, organization_name)::text AS name,
       phone, url, hours, verified_at, expires_at,
       (CASE WHEN expires_at <= statement_timestamp() THEN 'expired' ELSE 'current' END)::text AS verification_status
FROM public.regional_contacts
WHERE region_id = sqlc.arg(region_id)::uuid
  AND NOT is_demo AND removed_at IS NULL
  AND verified_at <= statement_timestamp()
  AND (sqlc.arg(category)::text = '' OR category = sqlc.arg(category)::text)
  AND (sqlc.arg(capability)::text = '' OR capabilities @> ARRAY[sqlc.arg(capability)::text])
  AND (sqlc.narg(after_id)::uuid IS NULL OR id > sqlc.narg(after_id)::uuid)
ORDER BY id LIMIT sqlc.arg(page_size)::integer;

-- name: TakeGeocodingSlot :one
INSERT INTO public.geocoding_limits (account_id, bucket_start, request_count)
VALUES ($1, date_trunc('minute', statement_timestamp()), 1)
ON CONFLICT (account_id) DO UPDATE
SET bucket_start = greatest(geocoding_limits.bucket_start, excluded.bucket_start),
    request_count = CASE WHEN geocoding_limits.bucket_start < excluded.bucket_start THEN 1 ELSE geocoding_limits.request_count + 1 END
WHERE geocoding_limits.bucket_start < excluded.bucket_start OR geocoding_limits.request_count < 30
RETURNING request_count;

-- name: PruneGeocodingLimits :exec
DELETE FROM public.geocoding_limits WHERE bucket_start < statement_timestamp() - interval '1 day';
