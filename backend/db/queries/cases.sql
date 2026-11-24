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
SELECT id FROM public.cases
WHERE id = $1 AND (
    author_id = $2 OR (visibility = 'listed' AND status IN ('open', 'accepted', 'in_progress'))
)
FOR SHARE;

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
INSERT INTO public.outbox_jobs (event_id, kind, dedup_key, available_at)
VALUES (sqlc.arg(event_id)::uuid, 'evaluate_case_dispatch',
        'evaluate_case_dispatch:' || sqlc.arg(event_id)::uuid::text, sqlc.arg(available_at)::timestamptz);

-- name: DeleteExpiredCaseCreateKey :exec
DELETE FROM public.idempotency_records
WHERE account_id = $1 AND operation = 'case.create' AND key_digest = $2 AND expires_at <= sqlc.arg(at)::timestamptz;

-- name: RecordCaseCreation :exec
INSERT INTO public.idempotency_records (account_id, operation, key_digest, command_digest, case_id, expires_at)
VALUES ($1, 'case.create', $2, $3, $4, $5);

-- name: PruneCaseCreationKeys :exec
DELETE FROM public.idempotency_records WHERE operation = 'case.create' AND expires_at <= statement_timestamp();

-- name: ReadOwnCase :one
SELECT c.id, c.author_id, c.region_id, c.related_case_id, c.animal_type, c.situation,
       c.observations, c.urgency, c.status, c.version, c.observed_at, c.updated_at,
       c.closed_at, c.outcome, c.outcome_note, c.cancel_reason,
       ST_X(l.exact_position::geometry)::double precision AS lon,
       ST_Y(l.exact_position::geometry)::double precision AS lat,
       (l.public_position IS NOT NULL)::boolean AS has_public_position,
       coalesce(ST_X(l.public_position::geometry), 0)::double precision AS public_lon,
       coalesce(ST_Y(l.public_position::geometry), 0)::double precision AS public_lat,
       l.source, l.accuracy_m, l.private_landmark, l.public_area, l.updated_at AS location_updated_at,
       d.description, d.reporter_is_nearby
FROM public.cases c
JOIN public.case_locations l ON l.case_id = c.id
JOIN public.case_private_details d ON d.case_id = c.id
WHERE c.id = $1 AND c.author_id = $2
FOR SHARE OF c;
