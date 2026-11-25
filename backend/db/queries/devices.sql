-- name: ReadActiveInstallation :one
SELECT device_id
FROM public.identity_families
WHERE id = sqlc.arg(family_id)::uuid AND account_id = sqlc.arg(account_id)::uuid
    AND revoked_at IS NULL AND device_id IS NOT NULL;

-- name: LockPushTokenDigest :exec
SELECT pg_advisory_xact_lock(hashtextextended(
    'animal-sos:push-token:' || encode(sqlc.arg(token_digest)::bytea, 'hex'), 0));

-- name: ExpirePushBindings :exec
UPDATE public.push_devices d
SET disabled_at = statement_timestamp(), updated_at = statement_timestamp(),
    token_cipher = NULL, token_digest = NULL, revision = revision + 1
WHERE d.disabled_at IS NULL
    AND (sqlc.narg(token_digest)::bytea IS NULL OR d.token_digest = sqlc.narg(token_digest)::bytea)
    AND NOT EXISTS (
        SELECT 1 FROM public.identity_families f
        JOIN public.identity_sessions s ON s.family_id = f.id AND s.consumed_at IS NULL
        WHERE f.id = d.family_id AND f.account_id = d.account_id AND f.device_id = d.device_id
          AND f.revoked_at IS NULL AND s.refresh_expires_at > statement_timestamp()
    );

-- name: RegisterPushDevice :one
INSERT INTO public.push_devices (account_id, family_id, device_id, platform, locale, token_cipher, token_digest)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (account_id, device_id) DO UPDATE SET
    revision = push_devices.revision + CASE WHEN push_devices.disabled_at IS NOT NULL
        OR push_devices.family_id <> EXCLUDED.family_id
        OR push_devices.platform <> EXCLUDED.platform
        OR push_devices.token_digest IS DISTINCT FROM EXCLUDED.token_digest THEN 1 ELSE 0 END,
    family_id = EXCLUDED.family_id, platform = EXCLUDED.platform, locale = EXCLUDED.locale,
    token_cipher = EXCLUDED.token_cipher, token_digest = EXCLUDED.token_digest, disabled_at = NULL,
    updated_at = clock_timestamp()
RETURNING id, device_id, platform, locale, updated_at;

-- name: DisableOwnedPushDevice :execrows
UPDATE public.push_devices
SET disabled_at = coalesce(disabled_at, clock_timestamp()),
    updated_at = CASE WHEN disabled_at IS NULL THEN clock_timestamp() ELSE updated_at END,
    revision = revision + CASE WHEN disabled_at IS NULL THEN 1 ELSE 0 END,
    token_cipher = NULL, token_digest = NULL
WHERE id = sqlc.arg(id)::uuid AND account_id = sqlc.arg(account_id)::uuid;
