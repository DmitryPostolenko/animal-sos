-- name: ReadCaseGrant :one
SELECT coalesce(c.author_id = sqlc.narg(actor_id)::uuid AND
    (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days'), false)::boolean AS reporter,
    a.id AS assignment_id
FROM public.cases c
JOIN public.service_regions r ON r.id = c.region_id
LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.ended_at IS NULL
    AND a.responder_id = sqlc.narg(actor_id)::uuid AND c.status IN ('accepted', 'in_progress')
    AND EXISTS (SELECT 1 FROM public.responder_case_matches m
        WHERE m.case_id = sqlc.arg(case_id)::uuid AND m.responder_id = sqlc.narg(actor_id)::uuid)
WHERE c.id = sqlc.arg(case_id) AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL AND (
    (c.author_id = sqlc.narg(actor_id)::uuid AND
        (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days'))
    OR a.id IS NOT NULL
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
       -- The worker records a dispatch wave. Availability can change before the case is assigned.
       CASE WHEN ro.case_id IS NULL THEN 'not_evaluated'
            WHEN c.status = 'open' THEN coalesce((
                SELECT 'waiting_for_acceptance' FROM public.responder_case_matches m
                WHERE m.case_id = c.id AND m.available LIMIT 1
            ), 'no_candidates')
            ELSE ro.response_state
       END::text AS response_state,
       CASE WHEN c.author_id = sqlc.arg(author_id)::uuid AND c.visibility = 'restricted' AND c.closed_at IS NULL THEN
            CASE WHEN c.status = 'open' THEN 'restricted_review'
                 WHEN EXISTS (SELECT 1 FROM public.operator_tasks t WHERE t.case_id = c.id
                              AND t.kind = 'assignment_hold' AND t.resolved_at IS NULL) THEN 'assignment_hold'
                 ELSE '' END
            ELSE '' END::text AS coordination_review,
       (SELECT linked.id FROM public.cases linked
        JOIN public.service_regions r ON r.id = linked.region_id
        WHERE linked.id = c.related_case_id AND linked.deletion_requested_at IS NULL AND (
            (linked.author_id = sqlc.arg(author_id)::uuid AND
                (linked.closed_at IS NULL OR linked.closed_at > statement_timestamp() - interval '90 days'))
            OR (r.enabled AND linked.visibility = 'listed' AND linked.status IN ('open', 'accepted', 'in_progress'))
        ) FOR SHARE OF linked, r)::uuid AS visible_related_case_id,
       (SELECT target.id FROM public.cases target
        JOIN public.service_regions r ON r.id = target.region_id
        WHERE target.id = c.duplicate_of_case_id AND target.deletion_requested_at IS NULL AND (
            (target.author_id = sqlc.arg(author_id)::uuid AND
                (target.closed_at IS NULL OR target.closed_at > statement_timestamp() - interval '90 days'))
            OR (r.enabled AND target.visibility = 'listed' AND target.status IN ('open', 'accepted', 'in_progress'))
        ) FOR SHARE OF target, r)::uuid AS visible_duplicate_of_id,
       ST_X(l.exact_position::geometry)::double precision AS lon,
       ST_Y(l.exact_position::geometry)::double precision AS lat,
       (l.public_position IS NOT NULL)::boolean AS has_public_position,
       coalesce(ST_X(l.public_position::geometry), 0)::double precision AS public_lon,
       coalesce(ST_Y(l.public_position::geometry), 0)::double precision AS public_lat,
       l.source, l.accuracy_m, l.private_landmark, l.public_area, l.updated_at AS location_updated_at,
       d.description, d.reporter_is_nearby,
       public.mobile_case_media_summary(sqlc.arg(author_id)::uuid, c.id, false)::jsonb AS participant_media,
       coalesce(CASE WHEN NOT sqlc.arg(assignee)::boolean OR a.share_reporter_phone THEN d.reporter_phone END, '')::text AS reporter_phone,
       a.id AS assignment_id, a.responder_id, a.started_at AS assigned_at, p.display_name AS responder_display_name
FROM public.cases c
JOIN public.case_locations l ON l.case_id = c.id
JOIN public.case_private_details d ON d.case_id = c.id
LEFT JOIN public.case_response_observations ro ON ro.case_id = c.id AND ro.dispatch_generation = c.dispatch_generation
LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.ended_at IS NULL AND c.status IN ('accepted', 'in_progress')
LEFT JOIN public.responder_profiles p ON p.user_id = a.responder_id
WHERE c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL AND (
    (NOT sqlc.arg(assignee)::boolean AND c.author_id = sqlc.arg(author_id)::uuid
        AND (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days'))
    OR (sqlc.arg(assignee)::boolean AND a.responder_id = sqlc.arg(author_id)::uuid
        AND (sqlc.narg(assignment_id)::uuid IS NULL OR a.id = sqlc.narg(assignment_id)::uuid)
        -- Bind the actor and any requested case before the spatial match.
        AND EXISTS (SELECT 1 FROM public.responder_case_matches m
            WHERE m.case_id = coalesce(sqlc.narg(case_id)::uuid, c.id)
              AND m.responder_id = sqlc.arg(author_id)::uuid))
  )
  AND (sqlc.narg(case_id)::uuid IS NULL OR c.id = sqlc.narg(case_id)::uuid)
  AND (sqlc.narg(before_time)::timestamptz IS NULL
       OR (c.updated_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY c.updated_at DESC, c.id DESC
LIMIT sqlc.arg(page_size)
FOR SHARE OF c;

-- name: ReadCaseEventPage :many
SELECT e.id, e.type, e.created_at, e.sequence,
       author.display_name AS actor_label,
       coalesce(CASE WHEN sqlc.arg(participant)::boolean THEN e.outcome END, '')::text AS event_outcome,
       o.id AS observation_id, o.observations, o.observed_at, o.private_note
FROM public.case_events e JOIN public.cases c ON c.id = e.case_id
LEFT JOIN public.identity_accounts author ON author.id = c.author_id AND e.actor_id = c.author_id AND author.status NOT IN ('deletion_pending','deleted')
    AND sqlc.arg(participant)::boolean
LEFT JOIN public.case_observations o ON o.case_id = c.id AND o.event_id = e.id
    AND e.type = 'observations_added' AND sqlc.arg(participant)::boolean
    AND NOT EXISTS (SELECT 1 FROM public.identity_accounts w WHERE w.id=o.author_id AND w.status IN ('deletion_pending','deleted'))
WHERE e.case_id = sqlc.arg(case_id) AND e.sequence > sqlc.arg(after_sequence)::bigint
  AND (
      (sqlc.arg(participant)::boolean AND e.visibility_class IN ('public', 'participant') AND e.type IN (
          'created', 'assigned', 'departed', 'arrived', 'animal_located', 'animal_secured',
          'location_updated', 'case_updated', 'observations_added', 'specialist_requested',
          'handover_recorded', 'assignment_released', 'completed', 'cancelled', 'reopened', 'moderation_changed'
      ))
      OR (NOT sqlc.arg(participant)::boolean AND e.visibility_class = 'public' AND e.type IN (
          'created', 'assigned', 'departed', 'arrived', 'assignment_released', 'completed', 'cancelled', 'reopened'
      ))
  )
ORDER BY e.sequence
LIMIT sqlc.arg(page_size);
