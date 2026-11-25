-- name: HasCurrentCaseDocuments :one
SELECT EXISTS (
    SELECT 1 FROM public.identity_document_acceptances
    WHERE account_id = $1 AND terms_version = $2 AND privacy_version = $3
)::boolean;

-- name: CasePublicationClock :one
SELECT clock_timestamp()::timestamptz;

-- name: FindCaseCreateRequest :one
SELECT case_id, command_digest FROM public.idempotency_records
WHERE account_id = $1 AND operation = 'case.create' AND key_digest = $2 AND expires_at > sqlc.arg(at)::timestamptz;

-- name: FindCaseByDraft :one
SELECT id, create_digest FROM public.cases WHERE author_id = $1 AND client_request_id = $2;

-- name: RecentPublications :one
SELECT count(*)::bigint AS total, min(created_at)::timestamptz AS oldest
FROM public.cases WHERE author_id = $1 AND created_at > sqlc.arg(after)::timestamptz;

-- name: FindVisibleRelatedCase :one
SELECT c.id FROM public.cases c JOIN public.service_regions r ON r.id = c.region_id
WHERE c.id = $1 AND (
    (c.author_id = $2 AND (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days'))
    OR (r.enabled AND c.visibility = 'listed' AND c.status IN ('open', 'accepted', 'in_progress'))
)
FOR SHARE OF c, r;

-- name: InsertPublishedCase :one
INSERT INTO public.cases (
    author_id, client_request_id, create_digest, ugc_rules_version, region_id,
    related_case_id, animal_type, situation, observations, urgency, visibility,
    observed_at, created_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13)
RETURNING id;

-- name: InsertPublishedLocation :exec
INSERT INTO public.case_locations (
    case_id, exact_position, public_position, source, accuracy_m, private_landmark, updated_at
) VALUES (
    $1,
    ST_SetSRID(ST_MakePoint(sqlc.arg(lon)::double precision, sqlc.arg(lat)::double precision), 4326)::geography,
    ST_SetSRID(ST_MakePoint(sqlc.narg(public_lon)::double precision, sqlc.narg(public_lat)::double precision), 4326)::geography,
    $2, $3, $4, $5
);

-- name: InsertPublishedDetails :exec
INSERT INTO public.case_private_details (case_id, description, reporter_is_nearby) VALUES ($1, $2, $3);

-- name: InsertCaseCreatedEvent :one
INSERT INTO public.case_events (case_id, sequence, type, actor_id, visibility_class, created_at)
VALUES ($1, 1, 'created', $2, $3, $4) RETURNING id;

-- name: EnqueueCaseDispatch :exec
INSERT INTO public.outbox_jobs (event_id, kind, dedup_key, available_at, dispatch_generation)
SELECT e.id, 'evaluate_case_dispatch', 'evaluate_case_dispatch:' || e.id::text,
    sqlc.arg(available_at)::timestamptz, c.dispatch_generation
FROM public.case_events e JOIN public.cases c ON c.id = e.case_id
WHERE e.id = sqlc.arg(event_id)::uuid;

-- name: DeleteExpiredCaseCreateKey :exec
DELETE FROM public.idempotency_records
WHERE account_id = $1 AND operation = 'case.create' AND key_digest = $2 AND expires_at <= sqlc.arg(at)::timestamptz;

-- name: RecordCaseCreation :exec
INSERT INTO public.idempotency_records (account_id, operation, key_digest, command_digest, case_id, expires_at)
VALUES ($1, 'case.create', $2, $3, $4, $5);

-- name: PruneCaseRequestKeys :exec
DELETE FROM public.idempotency_records WHERE operation IN ('case.create', 'case.update', 'case.follow', 'case.observation', 'case.claim', 'case.release')
    AND expires_at <= statement_timestamp();
