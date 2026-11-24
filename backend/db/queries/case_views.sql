-- name: ReadCaseGrant :one
SELECT coalesce(c.author_id = sqlc.narg(actor_id)::uuid AND
    (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days'), false)::boolean AS reporter
FROM public.cases c
JOIN public.service_regions r ON r.id = c.region_id
WHERE c.id = sqlc.arg(case_id) AND (
    (c.author_id = sqlc.narg(actor_id)::uuid AND
        (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days'))
    OR (r.enabled AND c.visibility = 'listed' AND c.status IN ('open', 'accepted', 'in_progress'))
)
FOR SHARE OF c, r;

-- name: ReadPublicCaseDetail :one
SELECT c.id, c.animal_type, c.situation, c.status, c.observed_at, c.updated_at,
       (l.public_position IS NOT NULL)::boolean AS has_public_position,
       coalesce(ST_X(l.public_position::geometry), 0)::double precision AS public_lon,
       coalesce(ST_Y(l.public_position::geometry), 0)::double precision AS public_lat,
       l.public_area
FROM public.cases c JOIN public.case_locations l ON l.case_id = c.id
JOIN public.service_regions r ON r.id = c.region_id
WHERE c.id = $1 AND r.enabled AND c.visibility = 'listed'
    AND c.status IN ('open', 'accepted', 'in_progress');

-- name: ReadOwnCasePage :many
SELECT c.id, c.author_id, c.region_id, c.animal_type, c.situation,
       c.observations, c.urgency, c.status, c.version, c.observed_at, c.updated_at,
       c.closed_at, c.outcome, c.outcome_note, c.cancel_reason,
       (SELECT linked.id FROM public.cases linked
        JOIN public.service_regions r ON r.id = linked.region_id
        WHERE linked.id = c.related_case_id AND (
            (linked.author_id = c.author_id AND
                (linked.closed_at IS NULL OR linked.closed_at > statement_timestamp() - interval '90 days'))
            OR (r.enabled AND linked.visibility = 'listed' AND linked.status IN ('open', 'accepted', 'in_progress'))
        ) FOR SHARE OF linked, r)::uuid AS visible_related_case_id,
       ST_X(l.exact_position::geometry)::double precision AS lon,
       ST_Y(l.exact_position::geometry)::double precision AS lat,
       (l.public_position IS NOT NULL)::boolean AS has_public_position,
       coalesce(ST_X(l.public_position::geometry), 0)::double precision AS public_lon,
       coalesce(ST_Y(l.public_position::geometry), 0)::double precision AS public_lat,
       l.source, l.accuracy_m, l.private_landmark, l.public_area, l.updated_at AS location_updated_at,
       d.description, d.reporter_is_nearby, d.reporter_phone
FROM public.cases c
JOIN public.case_locations l ON l.case_id = c.id
JOIN public.case_private_details d ON d.case_id = c.id
WHERE c.author_id = sqlc.arg(author_id)
  AND (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days')
  AND (sqlc.narg(case_id)::uuid IS NULL OR c.id = sqlc.narg(case_id)::uuid)
  AND (sqlc.narg(before_time)::timestamptz IS NULL
       OR (c.updated_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY c.updated_at DESC, c.id DESC
LIMIT sqlc.arg(page_size)
FOR SHARE OF c;

-- name: ReadCaseEventPage :many
SELECT e.id, e.type, e.created_at, e.sequence,
       author.display_name AS actor_label, terminal.outcome,
       o.id AS observation_id, o.observations, o.observed_at, o.private_note
FROM public.case_events e JOIN public.cases c ON c.id = e.case_id
LEFT JOIN public.identity_accounts author ON author.id = c.author_id AND e.actor_id = c.author_id
    AND sqlc.arg(reporter)::boolean
LEFT JOIN public.cases terminal ON terminal.id = c.id AND e.type = 'completed' AND sqlc.arg(reporter)::boolean
LEFT JOIN public.case_observations o ON o.case_id = c.id AND o.event_id = e.id
    AND e.type = 'observations_added' AND sqlc.arg(reporter)::boolean
WHERE e.case_id = sqlc.arg(case_id) AND e.sequence > sqlc.arg(after_sequence)::bigint
  AND (
      (sqlc.arg(reporter)::boolean AND e.visibility_class IN ('public', 'participant') AND e.type IN (
          'created', 'assigned', 'departed', 'arrived', 'animal_located', 'animal_secured',
          'location_updated', 'case_updated', 'observations_added', 'specialist_requested',
          'handover_recorded', 'assignment_released', 'completed', 'cancelled', 'reopened', 'moderation_changed'
      ))
      OR (NOT sqlc.arg(reporter)::boolean AND e.visibility_class = 'public' AND e.type IN (
          'created', 'assigned', 'departed', 'arrived', 'assignment_released', 'completed', 'cancelled', 'reopened'
      ))
  )
ORDER BY e.sequence
LIMIT sqlc.arg(page_size);
