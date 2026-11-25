-- name: StoreResponseState :exec
INSERT INTO public.case_response_observations (case_id, dispatch_generation, response_state, due_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (case_id) DO UPDATE SET dispatch_generation = EXCLUDED.dispatch_generation,
    response_state = EXCLUDED.response_state, due_at = EXCLUDED.due_at;

-- name: ScheduleResponseEvaluation :exec
INSERT INTO public.outbox_jobs (event_id, kind, dedup_key, available_at, dispatch_generation)
VALUES (sqlc.arg(event_id)::uuid, 'evaluate_case_response', 'evaluate_case_response:' || sqlc.arg(event_id)::text,
    sqlc.arg(due_at)::timestamptz, sqlc.arg(dispatch_generation)::integer)
ON CONFLICT (dedup_key) DO NOTHING;

-- name: HasResponseCandidates :one
SELECT EXISTS (SELECT 1 FROM public.responder_case_matches WHERE case_id = $1 AND available)::boolean;

-- name: RecordOperatorSignal :exec
WITH task AS (
    INSERT INTO public.operator_tasks (region_id, case_id, kind, dispatch_generation, activity_version, due_at)
    SELECT c.region_id, c.id, sqlc.arg(kind)::text, c.dispatch_generation,
        CASE WHEN sqlc.arg(kind)::text = 'stalled' THEN c.version ELSE 0 END, sqlc.arg(due_at)::timestamptz
    FROM public.cases c WHERE c.id = sqlc.arg(case_id)::uuid
    ON CONFLICT (case_id, dispatch_generation, kind, activity_version) DO NOTHING
    RETURNING case_id, kind
), event AS (
    INSERT INTO public.case_events (case_id, sequence, type, visibility_class, created_at)
    SELECT t.case_id, (SELECT coalesce(max(e.sequence), 0) + 1 FROM public.case_events e WHERE e.case_id = t.case_id),
        t.kind, 'staff', statement_timestamp()
    FROM task t RETURNING id, case_id, type
)
INSERT INTO public.in_app_notifications (event_id, case_id, recipient_id, type)
SELECT e.id, c.id, c.author_id, e.type FROM event e JOIN public.cases c ON c.id = e.case_id
WHERE e.type IN ('no_candidates', 'no_response');

-- name: LockStalledCases :many
SELECT c.id, c.updated_at, c.urgency FROM public.cases c
JOIN public.service_regions r ON r.id = c.region_id AND r.enabled
JOIN public.identity_accounts reporter ON reporter.id = c.author_id AND reporter.status = 'active'
WHERE c.status IN ('accepted', 'in_progress') AND c.visibility <> 'hidden'
    AND c.updated_at <= statement_timestamp() - interval '1 millisecond' *
        CASE WHEN c.urgency = 'urgent' THEN sqlc.arg(urgent_ms)::bigint ELSE sqlc.arg(standard_ms)::bigint END
    AND EXISTS (SELECT 1 FROM public.case_assignments a WHERE a.case_id = c.id AND a.ended_at IS NULL)
    AND NOT EXISTS (SELECT 1 FROM public.operator_tasks t WHERE t.case_id = c.id AND t.kind = 'stalled'
        AND t.dispatch_generation = c.dispatch_generation AND t.activity_version = c.version)
ORDER BY c.updated_at, c.id LIMIT sqlc.arg(batch_size)::integer
FOR UPDATE OF c SKIP LOCKED FOR SHARE OF r, reporter SKIP LOCKED;
