-- name: ReadEligibleResponderCases :many
SELECT c.id, c.animal_type, c.situation, c.status, c.observed_at, c.updated_at, c.observations, c.urgency, c.version,
       (l.public_position IS NOT NULL)::boolean AS has_public_position,
       coalesce(ST_X(l.public_position::geometry), 0)::double precision AS public_lon,
       coalesce(ST_Y(l.public_position::geometry), 0)::double precision AS public_lat, l.public_area,
       coalesce(round(ST_Distance(p.area_center, l.public_position) / 100)::integer * 100, 0)::integer AS public_distance_m
FROM public.responder_profiles p
JOIN public.service_regions r ON r.id = p.region_id
JOIN public.cases c ON c.region_id = r.id
JOIN public.case_locations l ON l.case_id = c.id
WHERE p.user_id = sqlc.arg(actor_id)::uuid
    AND p.verification_status = 'approved' AND p.availability = 'available' AND r.enabled
    AND p.radius_m <= coalesce((r.policy_config->>'responder_radius_max_m')::integer, 50000)
    AND ST_Covers(r.polygon, p.area_center::geometry)
    AND c.author_id IS DISTINCT FROM p.user_id
    AND c.status = 'open' AND c.visibility = 'listed'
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
        WHERE b.blocker_id = c.author_id AND b.blocked_user_id = p.user_id)
    AND (sqlc.narg(case_id)::uuid IS NULL OR c.id = sqlc.narg(case_id)::uuid)
    AND (sqlc.narg(before_time)::timestamptz IS NULL
        OR (c.updated_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY c.updated_at DESC, c.id DESC
LIMIT sqlc.arg(page_size)
FOR SHARE OF p, r, c;
