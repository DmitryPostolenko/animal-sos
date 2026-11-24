-- name: LockPublicCaseForFollowUp :one
SELECT c.status
FROM public.cases c
JOIN public.service_regions r ON r.id = c.region_id
WHERE c.id = $1 AND r.enabled AND c.visibility = 'listed'
    AND c.status IN ('open', 'accepted', 'in_progress')
FOR UPDATE OF c
FOR SHARE OF r;

-- name: EnsureCaseFollow :exec
INSERT INTO public.case_follows (case_id, user_id, source, created_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (case_id, user_id) DO NOTHING;

-- name: RemoveCaseFollow :exec
DELETE FROM public.case_follows WHERE case_id = $1 AND user_id = $2;

-- name: InsertWitnessObservation :one
INSERT INTO public.case_observations
    (case_id, event_id, author_id, observations, observed_at, private_note, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: FindCaseFollowUpRequest :one
SELECT case_id, command_digest, observation_id
FROM public.idempotency_records
WHERE account_id = $1 AND operation = $2 AND key_digest = $3 AND expires_at > sqlc.arg(at)::timestamptz;

-- name: DeleteExpiredCaseFollowUpKey :exec
DELETE FROM public.idempotency_records
WHERE account_id = $1 AND operation = $2 AND key_digest = $3 AND expires_at <= sqlc.arg(at)::timestamptz;

-- name: RecordCaseFollowUp :exec
INSERT INTO public.idempotency_records (account_id, operation, key_digest, command_digest, case_id, observation_id, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ReadWitnessReceipt :one
SELECT id, case_id, created_at FROM public.case_observations
WHERE id = $1 AND case_id = $2 AND author_id = $3;
