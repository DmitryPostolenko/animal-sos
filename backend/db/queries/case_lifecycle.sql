-- name: ReadCaseMilestone :one
SELECT EXISTS (SELECT 1 FROM public.case_events WHERE assignment_id = $1 AND type = $2)::boolean;

-- name: InsertLifecycleEvent :one
INSERT INTO public.case_events (case_id, sequence, type, actor_id, assignment_id, visibility_class, private_note, outcome, created_at)
VALUES (sqlc.arg(case_id)::uuid,
        (SELECT coalesce(max(sequence), 0) + 1 FROM public.case_events WHERE case_id = sqlc.arg(case_id)::uuid),
        sqlc.arg(type)::text, sqlc.arg(actor_id)::uuid, sqlc.narg(assignment_id)::uuid,
        sqlc.arg(visibility)::text, sqlc.narg(private_note)::text, sqlc.narg(outcome)::text, sqlc.arg(at)::timestamptz)
RETURNING id;

-- name: ApplyLifecycleProgress :exec
UPDATE public.cases SET
    status = sqlc.arg(status)::text, version = version + 1, updated_at = sqlc.arg(at)::timestamptz
WHERE id = sqlc.arg(case_id)::uuid;

-- name: ApplyLifecycleClosure :exec
UPDATE public.cases SET
    status = sqlc.arg(status)::text, closed_at = sqlc.arg(at)::timestamptz, updated_at = sqlc.arg(at)::timestamptz,
    version = version + 1, outcome = sqlc.narg(outcome)::text, outcome_note = sqlc.narg(outcome_note)::text,
    cancel_reason = sqlc.narg(cancel_reason)::text,
    duplicate_of_case_id = sqlc.narg(duplicate_of_id)::uuid,
    closing_assignment_id = sqlc.narg(assignment_id)::uuid, closing_event_id = sqlc.arg(event_id)::uuid
WHERE id = sqlc.arg(case_id)::uuid;

-- name: ApplyLifecycleReopen :exec
UPDATE public.cases SET status = 'open', closed_at = NULL, outcome = NULL, outcome_note = NULL, cancel_reason = NULL,
    closing_assignment_id = NULL, closing_event_id = NULL, duplicate_of_case_id = NULL,
    version = version + 1, dispatch_generation = dispatch_generation + 1, updated_at = sqlc.arg(at)::timestamptz
WHERE id = sqlc.arg(case_id)::uuid;

-- name: ResolveQueuedCaseReviews :exec
UPDATE public.case_review_requests SET state = 'resolved' WHERE case_id = $1 AND state = 'queued';

-- name: FindCaseReview :one
SELECT id FROM public.case_review_requests WHERE case_id = $1 AND case_version = $2 AND type = $3 AND reporter_id = $4;

-- name: CreateCaseReview :one
INSERT INTO public.case_review_requests (case_id, reporter_id, case_version, type, reason, note, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id;

-- name: ReadCaseReview :one
SELECT id, case_id, type, state, created_at FROM public.case_review_requests
WHERE id = $1 AND case_id = $2 AND reporter_id = $3;

-- name: FindCaseLifecycleRequest :one
SELECT case_id, assignment_id, review_request_id, command_digest
FROM public.case_transition_requests
WHERE account_id = $1 AND operation = $2 AND key_digest = $3 AND expires_at > sqlc.arg(at)::timestamptz;

-- name: RecordCaseLifecycleRequest :exec
INSERT INTO public.case_transition_requests (
    account_id, operation, key_digest, command_digest, case_id, assignment_id, review_request_id, expires_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (account_id, operation, key_digest) DO UPDATE SET
    command_digest = EXCLUDED.command_digest, case_id = EXCLUDED.case_id, assignment_id = EXCLUDED.assignment_id,
    review_request_id = EXCLUDED.review_request_id, expires_at = EXCLUDED.expires_at
WHERE case_transition_requests.expires_at <= clock_timestamp();

-- name: PruneCaseLifecycleRequests :exec
DELETE FROM public.case_transition_requests WHERE expires_at <= statement_timestamp();

-- name: ReadClosedAssigneeCases :many
SELECT c.id, c.updated_at, c.status, c.closed_at, c.outcome, c.cancel_reason, a.id AS assignment_id,
       e.id AS event_id, e.type AS event_type, e.created_at AS event_at
FROM public.cases c
JOIN public.case_assignments a ON a.id = c.closing_assignment_id AND a.case_id = c.id
JOIN public.case_events e ON e.id = c.closing_event_id AND e.case_id = c.id
WHERE a.responder_id = sqlc.arg(actor_id)::uuid
    AND (sqlc.narg(case_id)::uuid IS NULL OR c.id = sqlc.narg(case_id)::uuid)
    AND c.status IN ('completed', 'cancelled') AND c.visibility <> 'hidden'
    AND a.ended_at IS NOT NULL AND c.closed_at > statement_timestamp() - interval '7 days'
    AND NOT EXISTS (SELECT 1 FROM public.user_blocks b
        WHERE b.blocker_id = c.author_id AND b.blocked_user_id = a.responder_id)
    AND NOT EXISTS (SELECT 1 FROM public.user_blocks b
        WHERE b.blocker_id = a.responder_id AND b.blocked_user_id = c.author_id)
    AND (sqlc.narg(before_time)::timestamptz IS NULL
        OR (c.updated_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY c.updated_at DESC, c.id DESC
LIMIT sqlc.arg(page_size)
FOR SHARE OF c;

-- name: QueueAssignmentHandoff :exec
INSERT INTO public.operator_tasks (region_id, case_id, kind, dispatch_generation, due_at)
SELECT c.region_id, c.id, 'assignment_handoff', c.dispatch_generation, clock_timestamp()
FROM public.cases c WHERE c.id = $1
ON CONFLICT (case_id, dispatch_generation, kind, activity_version) DO NOTHING;
