-- name: ListRecentPublicCases :many
SELECT c.id, c.animal_type, c.situation, c.status, c.observed_at, c.updated_at, l.public_area,
       (l.public_position IS NOT NULL)::boolean AS has_public_position,
       coalesce(ST_X(l.public_position::geometry), 0)::double precision AS lon,
       coalesce(ST_Y(l.public_position::geometry), 0)::double precision AS lat
FROM public.cases c
JOIN public.case_locations l ON l.case_id = c.id
JOIN public.service_regions r ON r.id = c.region_id
WHERE r.enabled AND c.visibility = 'listed' AND c.status IN ('open', 'accepted', 'in_progress')
  AND (sqlc.narg(region_id)::uuid IS NULL OR c.region_id = sqlc.narg(region_id)::uuid)
  AND (sqlc.arg(animal_type)::text = '' OR c.animal_type = sqlc.arg(animal_type)::text)
  AND (sqlc.arg(situation)::text = '' OR c.situation = sqlc.arg(situation)::text)
  AND (sqlc.arg(status)::text = '' OR c.status = sqlc.arg(status)::text)
  AND (sqlc.narg(after_id)::uuid IS NULL OR (c.updated_at, c.id) < (sqlc.narg(after_updated_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY c.updated_at DESC, c.id DESC
LIMIT sqlc.arg(page_size)::integer;

-- name: PublicSearchRadiusCap :one
SELECT coalesce(min(coalesce((r.policy_config->>'responder_radius_max_m')::integer, 50000)), 50000)::integer AS radius_cap
FROM public.service_regions r
WHERE r.enabled AND (
    r.id = sqlc.narg(region_id)::uuid OR (
        sqlc.narg(region_id)::uuid IS NULL AND
        ST_Covers(r.polygon, ST_SetSRID(ST_MakePoint(sqlc.arg(center_lon)::double precision, sqlc.arg(center_lat)::double precision), 4326))
    )
);

-- name: ListSpatialPublicCases :many
WITH search AS (
    SELECT ST_MakeEnvelope(sqlc.arg(west)::double precision, sqlc.arg(south)::double precision,
                           sqlc.arg(east)::double precision, sqlc.arg(north)::double precision, 4326) AS bbox,
           ST_SetSRID(ST_MakePoint(sqlc.arg(center_lon)::double precision, sqlc.arg(center_lat)::double precision), 4326)::geography AS center
), matches AS MATERIALIZED (
    SELECT c.id, c.animal_type, c.situation, c.status, c.observed_at, c.updated_at, l.public_area,
           l.public_position,
           coalesce((r.policy_config->>'responder_radius_max_m')::integer, 50000)::integer AS radius_cap
    FROM public.case_locations l
    JOIN public.cases c ON c.id = l.case_id
    JOIN public.service_regions r ON r.id = c.region_id
    CROSS JOIN search
    WHERE l.public_position IS NOT NULL AND r.enabled
      AND c.visibility = 'listed' AND c.status IN ('open', 'accepted', 'in_progress')
      AND (sqlc.narg(region_id)::uuid IS NULL OR c.region_id = sqlc.narg(region_id)::uuid)
      AND (sqlc.arg(animal_type)::text = '' OR c.animal_type = sqlc.arg(animal_type)::text)
      AND (sqlc.arg(situation)::text = '' OR c.situation = sqlc.arg(situation)::text)
      AND (sqlc.arg(status)::text = '' OR c.status = sqlc.arg(status)::text)
      AND (
          (sqlc.arg(radius_m)::integer = 0 AND ST_Covers(search.bbox, l.public_position::geometry)) OR
          (sqlc.arg(radius_m)::integer > 0 AND ST_DWithin(l.public_position, search.center, sqlc.arg(radius_m)::integer))
      )
    LIMIT sqlc.arg(candidate_limit)::integer
)
SELECT m.id, m.animal_type, m.situation, m.status, m.observed_at, m.updated_at, m.public_area, m.radius_cap,
       ST_X(m.public_position::geometry)::double precision AS lon,
       ST_Y(m.public_position::geometry)::double precision AS lat,
       (CASE WHEN sqlc.arg(radius_m)::integer > 0 THEN ST_Distance(m.public_position, search.center) ELSE 0 END)::double precision AS distance_m
FROM matches m CROSS JOIN search
ORDER BY distance_m, CASE WHEN sqlc.arg(radius_m)::integer > 0 THEN m.id END ASC, m.updated_at DESC, m.id DESC;
