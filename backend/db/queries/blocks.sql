-- name: ReadCaseInteractionAuthor :one
SELECT author_id FROM public.cases WHERE id = $1;

-- name: LockInteractionPair :exec
SELECT pg_advisory_xact_lock(hashtextextended(
    'animal-sos:interaction-pair:' || least(sqlc.arg(first_user_id)::uuid, sqlc.arg(second_user_id)::uuid)::text ||
    ':' || greatest(sqlc.arg(first_user_id)::uuid, sqlc.arg(second_user_id)::uuid)::text, 0));

-- name: LockBlockActor :exec
SELECT pg_advisory_xact_lock(hashtextextended('animal-sos:block-actor:' || sqlc.arg(actor_id)::uuid::text, 0));

-- name: ReadDirectionalBlock :one
SELECT id FROM public.user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2;

-- name: InsertDirectionalBlock :one
INSERT INTO public.user_blocks (blocker_id, blocked_user_id)
VALUES ($1, $2) RETURNING id;

-- name: DeleteDirectionalBlock :exec
DELETE FROM public.user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2;

-- name: HasRecentInteraction :one
SELECT EXISTS (
    SELECT 1
    FROM public.cases c
    JOIN public.case_assignments a ON a.case_id = c.id
    WHERE (
        (c.author_id = sqlc.arg(actor_id)::uuid AND a.responder_id = sqlc.arg(peer_id)::uuid) OR
        (c.author_id = sqlc.arg(peer_id)::uuid AND a.responder_id = sqlc.arg(actor_id)::uuid)
    )
    AND (a.ended_at IS NULL OR a.ended_at > statement_timestamp() - interval '90 days')
    AND (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days')
)::boolean;

-- name: FindPairActiveCases :many
SELECT c.id
FROM public.cases c
JOIN public.case_assignments a ON a.case_id = c.id AND a.ended_at IS NULL
WHERE (
    (c.author_id = sqlc.arg(actor_id)::uuid AND a.responder_id = sqlc.arg(peer_id)::uuid) OR
    (c.author_id = sqlc.arg(peer_id)::uuid AND a.responder_id = sqlc.arg(actor_id)::uuid)
)
ORDER BY c.id;

-- name: SupersedeBlockedMessages :exec
UPDATE public.outbox_jobs j
SET status = 'superseded', lease_until = NULL, lease_token = NULL, last_error_code = 'RELATIONSHIP_BLOCKED'
FROM public.case_messages m
JOIN public.case_assignments a ON a.case_id = m.case_id AND a.id = m.assignment_id
JOIN public.cases c ON c.id = m.case_id
WHERE j.event_id = m.event_id AND j.kind = 'case_message' AND j.status IN ('pending', 'leased')
    AND (
        (c.author_id = sqlc.arg(actor_id)::uuid AND a.responder_id = sqlc.arg(peer_id)::uuid) OR
        (c.author_id = sqlc.arg(peer_id)::uuid AND a.responder_id = sqlc.arg(actor_id)::uuid)
    );

-- name: FindBlockRequest :one
SELECT command_digest, block_id, affected_case_ids
FROM public.user_block_requests
WHERE actor_id = $1 AND operation = $2 AND key_digest = $3 AND expires_at > clock_timestamp();

-- name: RecordBlockRequest :exec
INSERT INTO public.user_block_requests (actor_id, operation, key_digest, command_digest, block_id, affected_case_ids, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp() + interval '24 hours')
ON CONFLICT (actor_id, operation, key_digest) DO UPDATE SET
    command_digest = EXCLUDED.command_digest, block_id = EXCLUDED.block_id,
    affected_case_ids = EXCLUDED.affected_case_ids, expires_at = EXCLUDED.expires_at
WHERE user_block_requests.expires_at <= clock_timestamp();

-- name: PruneBlockRequests :exec
DELETE FROM public.user_block_requests WHERE expires_at <= statement_timestamp();

-- name: ReadBlockAffectedCases :many
SELECT c.id, c.status
FROM public.cases c JOIN public.service_regions r ON r.id = c.region_id
WHERE c.id = ANY(sqlc.arg(case_ids)::uuid[]) AND (
    (c.author_id = sqlc.arg(actor_id)::uuid
        AND (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days'))
    OR (r.enabled AND c.visibility = 'listed' AND c.status IN ('open', 'accepted', 'in_progress'))
    OR (c.status IN ('accepted', 'in_progress') AND EXISTS (
        SELECT 1 FROM public.case_assignments a
        JOIN public.responder_case_matches m ON m.case_id = a.case_id AND m.responder_id = a.responder_id
        WHERE a.case_id = c.id AND a.ended_at IS NULL AND a.responder_id = sqlc.arg(actor_id)::uuid
    ))
)
ORDER BY c.id;
