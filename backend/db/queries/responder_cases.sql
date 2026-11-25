-- name: ReadEligibleResponderCases :many
SELECT c.id, c.animal_type, c.situation, c.status, c.observed_at, c.updated_at, c.observations, c.urgency, c.version,
       (l.public_position IS NOT NULL)::boolean AS has_public_position,
       coalesce(ST_X(l.public_position::geometry), 0)::double precision AS public_lon,
       coalesce(ST_Y(l.public_position::geometry), 0)::double precision AS public_lat, l.public_area,
       coalesce(round(ST_Distance(m.area_center, l.public_position) / 100)::integer * 100, 0)::integer AS public_distance_m,
       public.mobile_case_media_summary(sqlc.arg(actor_id)::uuid, c.id, true)::jsonb AS media_placeholders
FROM public.responder_case_matches m
JOIN public.cases c ON c.id = m.case_id
JOIN public.case_locations l ON l.case_id = c.id
WHERE m.responder_id = sqlc.arg(actor_id)::uuid AND m.available
    AND c.status = 'open' AND c.visibility = 'listed'
    AND (sqlc.narg(case_id)::uuid IS NULL OR c.id = sqlc.narg(case_id)::uuid)
    AND (sqlc.narg(before_time)::timestamptz IS NULL
        OR (c.updated_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY c.updated_at DESC, c.id DESC
LIMIT sqlc.arg(page_size)
FOR SHARE OF c;
