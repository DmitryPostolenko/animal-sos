-- name: ListPossibleDuplicateCases :many
WITH search AS (
    SELECT ST_SetSRID(ST_MakePoint(sqlc.arg(center_lon)::double precision,
                                   sqlc.arg(center_lat)::double precision), 4326)::geography AS center
), candidates AS (
    SELECT c.id, c.animal_type, c.situation, c.status, c.observed_at, c.updated_at, l.public_area,
           l.public_position,
           ST_Distance(l.public_position, search.center)::double precision AS distance_m
    FROM public.case_locations l
    JOIN public.cases c ON c.id = l.case_id
    JOIN public.service_regions r ON r.id = c.region_id
    CROSS JOIN search
    WHERE l.public_position IS NOT NULL
      AND ST_DWithin(l.public_position, search.center, 300)
      AND r.enabled AND c.visibility = 'listed' AND c.status = 'open'
      AND c.animal_type = sqlc.arg(animal_type)::text
      AND c.observed_at BETWEEN transaction_timestamp() - interval '24 hours' AND transaction_timestamp()
)
SELECT id, animal_type, situation, status, observed_at, updated_at, public_area, distance_m,
       ST_X(public_position::geometry)::double precision AS lon,
       ST_Y(public_position::geometry)::double precision AS lat
FROM candidates
WHERE sqlc.narg(after_id)::uuid IS NULL
   OR (distance_m, id) > (sqlc.arg(after_distance_m)::double precision, sqlc.narg(after_id)::uuid)
ORDER BY distance_m, id
LIMIT sqlc.arg(page_size)::integer;
