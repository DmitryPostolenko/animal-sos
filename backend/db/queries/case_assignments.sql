-- name: LockCaseForAssignment :one
SELECT c.author_id, c.status, c.visibility, c.version, r.enabled AS region_enabled
FROM public.cases c JOIN public.service_regions r ON r.id = c.region_id
WHERE c.id = sqlc.arg(id) AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
    AND (NOT sqlc.arg(open_only)::boolean OR c.status = 'open')
FOR UPDATE OF c FOR SHARE OF r;

-- name: LockNonOpenCaseForClaim :one
SELECT c.author_id, c.status, c.visibility, c.version, r.enabled AS region_enabled
FROM public.cases c JOIN public.service_regions r ON r.id = c.region_id
WHERE c.id = $1 AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
    AND c.status <> 'open'
FOR SHARE OF c, r;

-- name: ReadActiveCaseAssignment :one
SELECT id, responder_id FROM public.case_assignments
WHERE case_id = $1 AND ended_at IS NULL;

-- name: MayClaimCase :one
SELECT EXISTS (
    SELECT 1 FROM public.responder_case_matches
    WHERE case_id = $1 AND responder_id = $2 AND available
)::boolean;

-- name: InsertCaseAssignment :one
INSERT INTO public.case_assignments (case_id, responder_id, started_at)
VALUES ($1, $2, $3) RETURNING id;

-- name: EndCaseAssignment :execrows
UPDATE public.case_assignments
SET ended_at = $2, end_reason = $3, share_reporter_phone = false
WHERE id = $1 AND ended_at IS NULL;

-- name: ApplyAssignmentTransition :exec
UPDATE public.cases
SET status = sqlc.arg(status)::text, version = version + 1,
    dispatch_generation = dispatch_generation + CASE WHEN sqlc.arg(status)::text = 'open' THEN 1 ELSE 0 END,
    updated_at = sqlc.arg(at)::timestamptz
WHERE id = sqlc.arg(id)::uuid;

-- name: InsertAssignmentEvent :one
INSERT INTO public.case_events (case_id, sequence, type, actor_id, visibility_class, created_at)
VALUES (
    sqlc.arg(case_id)::uuid,
    (SELECT coalesce(max(sequence), 0) + 1 FROM public.case_events WHERE case_id = sqlc.arg(case_id)::uuid),
    sqlc.arg(type)::text, sqlc.arg(actor_id)::uuid, 'public', sqlc.arg(at)::timestamptz
) RETURNING id;

-- name: EnqueueAssignmentNotice :exec
INSERT INTO public.outbox_jobs (event_id, kind, dedup_key, available_at, status)
VALUES (sqlc.arg(event_id)::uuid, sqlc.arg(kind)::text,
        sqlc.arg(kind)::text || ':' || sqlc.arg(event_id)::uuid::text, sqlc.arg(at)::timestamptz,
        -- Staff work already exists in operator_tasks or case_review_requests.
        -- 'done' records that handoff, independently of the human decision.
        CASE WHEN sqlc.arg(kind)::text IN (
            'operator_case_blocked', 'operator_eligibility_changed',
            'case_cancel_requested', 'case_reopen_requested'
        ) THEN 'done' ELSE 'pending' END);

-- name: FindAssignmentRequest :one
SELECT case_id, assignment_id, command_digest FROM public.idempotency_records
WHERE account_id = $1 AND operation = $2 AND key_digest = $3 AND expires_at > sqlc.arg(at)::timestamptz;

-- name: RecordAssignmentRequest :exec
INSERT INTO public.idempotency_records (account_id, operation, key_digest, command_digest, case_id, assignment_id, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (account_id, operation, key_digest) DO UPDATE SET
    command_digest = EXCLUDED.command_digest, case_id = EXCLUDED.case_id,
    assignment_id = EXCLUDED.assignment_id, expires_at = EXCLUDED.expires_at
WHERE idempotency_records.expires_at <= clock_timestamp();

-- name: QueueVoluntaryRelease :exec
INSERT INTO public.operator_tasks (region_id, case_id, kind, dispatch_generation, due_at)
SELECT c.region_id, c.id, 'voluntary_release', c.dispatch_generation, c.updated_at
FROM public.cases c WHERE c.id = $1
ON CONFLICT (case_id, dispatch_generation, kind, activity_version) DO NOTHING;

-- name: QueueRestrictedCoordination :exec
SELECT public.queue_restricted_coordination(sqlc.arg(case_id)::uuid);
