-- name: LockReporterCaseForUpdate :one
SELECT region_id, status, version, visibility, animal_type, situation, observations, urgency, observed_at
FROM public.cases
WHERE id = $1 AND author_id = $2 AND deletion_requested_at IS NULL AND private_data_erased_at IS NULL
  AND (closed_at IS NULL OR closed_at > statement_timestamp() - interval '90 days')
FOR UPDATE;

-- name: LockCasePatchAssignment :one
SELECT id, responder_id FROM public.case_assignments
WHERE case_id = $1 AND ended_at IS NULL
FOR UPDATE;

-- name: CasePatchAssignmentMatches :one
SELECT EXISTS (
    SELECT 1 FROM public.responder_case_matches
    WHERE case_id = $1 AND responder_id = $2
)::boolean;

-- name: SetCasePatchPhoneSharing :exec
UPDATE public.case_assignments SET share_reporter_phone = $2
WHERE id = $1 AND ended_at IS NULL;

-- name: ReadCasePatchPoint :one
SELECT ST_X(exact_position::geometry)::double precision AS lon,
       ST_Y(exact_position::geometry)::double precision AS lat
FROM public.case_locations
WHERE case_id = $1;

-- name: FindCaseUpdateRequest :one
SELECT case_id, command_digest FROM public.idempotency_records
WHERE account_id = $1 AND operation = 'case.update' AND key_digest = $2 AND expires_at > sqlc.arg(at)::timestamptz;

-- name: DeleteExpiredCaseUpdateKey :exec
DELETE FROM public.idempotency_records
WHERE account_id = $1 AND operation = 'case.update' AND key_digest = $2 AND expires_at <= sqlc.arg(at)::timestamptz;

-- name: RecordCaseUpdate :exec
INSERT INTO public.idempotency_records (account_id, operation, key_digest, command_digest, case_id, expires_at)
VALUES ($1, 'case.update', $2, $3, $4, $5);

-- name: ApplyCasePatch :exec
UPDATE public.cases
SET animal_type = $2, situation = $3, observations = $4, urgency = $5, observed_at = $6,
    visibility = $7, updated_at = $8, version = version + 1,
    dispatch_generation = dispatch_generation + CASE WHEN sqlc.arg(reevaluate)::boolean THEN 1 ELSE 0 END
WHERE id = $1;

-- name: ApplyCaseLocationPatch :exec
UPDATE public.case_locations
SET exact_position = CASE WHEN sqlc.arg(set_location)::boolean THEN
        ST_SetSRID(ST_MakePoint(sqlc.arg(lon)::double precision, sqlc.arg(lat)::double precision), 4326)::geography
        ELSE exact_position END,
    source = CASE WHEN sqlc.arg(set_location)::boolean THEN sqlc.arg(source)::text ELSE source END,
    accuracy_m = CASE WHEN sqlc.arg(set_location)::boolean THEN sqlc.narg(accuracy_m)::double precision ELSE accuracy_m END,
    updated_at = CASE WHEN sqlc.arg(set_location)::boolean THEN sqlc.arg(updated_at)::timestamptz ELSE updated_at END,
    private_landmark = CASE WHEN sqlc.arg(set_landmark)::boolean THEN sqlc.narg(private_landmark)::text ELSE private_landmark END,
    public_position = CASE WHEN sqlc.arg(reproject)::boolean THEN
        ST_SetSRID(ST_MakePoint(sqlc.narg(public_lon)::double precision, sqlc.narg(public_lat)::double precision), 4326)::geography
        ELSE public_position END,
    public_area = CASE WHEN sqlc.arg(clear_public_area)::boolean THEN NULL ELSE public_area END
WHERE case_id = $1;

-- name: ApplyCasePrivatePatch :exec
UPDATE public.case_private_details
SET description = CASE WHEN sqlc.arg(set_description)::boolean THEN sqlc.narg(description)::text ELSE description END,
    reporter_is_nearby = coalesce(sqlc.narg(reporter_is_nearby)::boolean, reporter_is_nearby),
    reporter_phone = CASE WHEN sqlc.arg(set_phone)::boolean THEN sqlc.narg(reporter_phone)::text ELSE reporter_phone END
WHERE case_id = $1;

-- name: InsertCasePatchedEvent :one
INSERT INTO public.case_events (case_id, sequence, type, actor_id, visibility_class, created_at)
VALUES (
    sqlc.arg(case_id)::uuid,
    (SELECT coalesce(max(sequence), 0) + 1 FROM public.case_events WHERE case_id = sqlc.arg(case_id)::uuid),
    sqlc.arg(type)::text, sqlc.arg(actor_id)::uuid, 'participant', sqlc.arg(created_at)::timestamptz
)
RETURNING id;
