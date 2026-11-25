-- name: ClaimNextPushJob :one
WITH due AS (
    SELECT j.id FROM public.outbound_push_jobs j
    WHERE (j.status = 'pending' AND j.available_at <= statement_timestamp())
       OR (j.status = 'leased' AND j.lease_until <= statement_timestamp())
    ORDER BY CASE WHEN j.status = 'leased' THEN j.lease_until ELSE j.available_at END, j.id
    LIMIT 1 FOR UPDATE SKIP LOCKED
), decision AS (
    SELECT j.id, CASE WHEN j.expires_at <= statement_timestamp() THEN 'superseded'
        WHEN j.attempts >= sqlc.arg(max_attempts)::integer THEN 'failed' ELSE 'leased' END AS outcome
    FROM due JOIN public.outbound_push_jobs j ON j.id = due.id
)
UPDATE public.outbound_push_jobs j
SET status = d.outcome,
    attempts = CASE WHEN d.outcome = 'leased' THEN j.attempts + 1 ELSE j.attempts END,
    lease_token = CASE WHEN d.outcome = 'leased' THEN gen_random_uuid() END,
    lease_until = CASE WHEN d.outcome = 'leased' THEN clock_timestamp() + sqlc.arg(lease_seconds)::integer * interval '1 second' END,
    last_error_code = CASE d.outcome WHEN 'superseded' THEN 'EXPIRED' WHEN 'failed' THEN 'ATTEMPTS_EXHAUSTED' END
FROM decision d WHERE d.id = j.id
RETURNING j.id, j.status, j.lease_token, j.attempts, j.expires_at;

-- name: ReadLivePushTarget :one
SELECT n.id AS notification_id, n.type, n.case_id::uuid AS case_id,
       d.account_id, d.device_id, d.token_cipher, d.locale
FROM public.outbound_push_jobs j
JOIN public.in_app_notification_projections n ON n.id = j.notification_id
JOIN public.push_devices d ON d.id = j.device_binding_id AND d.account_id = n.recipient_id
JOIN public.identity_accounts u ON u.id = d.account_id AND u.status = 'active'
JOIN public.identity_families f ON f.id = d.family_id AND f.account_id = d.account_id
WHERE j.id = sqlc.arg(id)::uuid AND j.status = 'leased' AND j.lease_token = sqlc.arg(lease_token)::uuid
    AND j.lease_until > clock_timestamp() AND j.expires_at > clock_timestamp()
    AND d.revision = j.device_revision AND d.disabled_at IS NULL
    AND f.revoked_at IS NULL AND f.device_id = d.device_id
    AND EXISTS (SELECT 1 FROM public.identity_sessions s WHERE s.family_id = f.id
        AND s.consumed_at IS NULL AND s.refresh_expires_at > clock_timestamp())
    AND (n.origin_case_id IS NULL OR (n.case_id IS NOT NULL AND EXISTS (
        SELECT 1 FROM public.cases c JOIN public.identity_accounts reporter ON reporter.id = c.author_id
        WHERE c.id = n.case_id AND reporter.status = 'active')))
    AND (n.type NOT IN ('eligible_case_opened', 'eligible_case_reopened') OR EXISTS (
        SELECT 1 FROM public.responder_profiles p WHERE p.user_id = n.recipient_id AND p.new_case_push));

-- name: FinishPushJob :exec
WITH finished AS (
    UPDATE public.outbound_push_jobs
    SET status = sqlc.arg(outcome)::text,
        available_at = CASE WHEN sqlc.arg(outcome)::text = 'pending'
            THEN least(expires_at, clock_timestamp() + sqlc.arg(delay_ms)::bigint * interval '1 millisecond')
            ELSE available_at END,
        last_error_code = nullif(sqlc.arg(error_code)::text, ''), lease_token = NULL, lease_until = NULL
    WHERE id = sqlc.arg(id)::uuid AND status = 'leased'
        AND lease_token = sqlc.arg(lease_token)::uuid AND lease_until > clock_timestamp()
    RETURNING device_binding_id, device_revision
)
UPDATE public.push_devices d
SET disabled_at = clock_timestamp(), updated_at = clock_timestamp(),
    token_cipher = NULL, token_digest = NULL, revision = d.revision + 1
FROM finished j WHERE sqlc.arg(error_code)::text = 'UNREGISTERED'
    AND d.id = j.device_binding_id AND d.revision = j.device_revision AND d.disabled_at IS NULL;
