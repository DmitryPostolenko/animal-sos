-- name: LockIdentityRateScope :exec
SELECT pg_advisory_xact_lock(sqlc.arg(lock_id)::bigint);

-- name: IdentityRateWindowStart :one
SELECT created_at
FROM public.identity_rate_events
WHERE scope_key = sqlc.arg(scope_key)
  AND created_at > sqlc.arg(window_start)::timestamptz
ORDER BY created_at DESC
LIMIT 1 OFFSET sqlc.arg(event_offset)::int;

-- name: LatestIdentityChallengeResend :one
SELECT resend_after FROM public.identity_challenges
WHERE email_key = $1
ORDER BY resend_after DESC LIMIT 1;

-- name: AddIdentityRateEvent :exec
INSERT INTO public.identity_rate_events (scope_key, created_at)
VALUES ($1, $2);

-- name: InvalidateIdentityChallenges :exec
UPDATE public.identity_challenges
SET invalidated_at = $2
WHERE email_key = $1 AND consumed_at IS NULL AND invalidated_at IS NULL;

-- name: CreateIdentityChallenge :exec
INSERT INTO public.identity_challenges (id, email, email_key, locale, code_digest, created_at, expires_at, resend_after, purpose, deletion_account_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: LockIdentityChallenge :one
SELECT id, email, locale, code_digest, expires_at, attempts, invalidated_at, consumed_at
FROM public.identity_challenges
WHERE id = $1 AND purpose = $2 FOR UPDATE;

-- name: CountIdentityChallengeAttempt :exec
UPDATE public.identity_challenges SET attempts = attempts + 1 WHERE id = $1;

-- name: ConsumeIdentityChallenge :exec
UPDATE public.identity_challenges SET consumed_at = $2 WHERE id = $1;

-- name: FindOrCreateIdentityAccount :one
INSERT INTO public.identity_accounts (email, locale)
VALUES ($1, $2)
ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
RETURNING id, status;

-- name: RecordIdentityDocuments :exec
INSERT INTO public.identity_document_acceptances (account_id, terms_version, privacy_version, accepted_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (account_id, terms_version, privacy_version) DO NOTHING;

-- name: CreateIdentityFamily :one
INSERT INTO public.identity_families (account_id, device_id)
VALUES ($1, $2)
RETURNING id;

-- name: CreateIdentitySession :one
INSERT INTO public.identity_sessions (family_id, access_digest, refresh_digest, access_expires_at, refresh_expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: FindIdentityRefreshOwner :one
SELECT family.account_id
FROM public.identity_sessions AS session
JOIN public.identity_families AS family ON family.id = session.family_id
WHERE session.refresh_digest = $1;

-- name: LockIdentityAccount :one
SELECT account.id, account.display_name, account.locale, account.status,
       EXISTS (SELECT 1 FROM public.responder_profiles r WHERE r.user_id = account.id
               AND r.verification_status = 'approved')::boolean AS responder_verified
FROM public.identity_accounts AS account
WHERE account.id = $1
FOR NO KEY UPDATE;

-- name: LockIdentityRefresh :one
SELECT session.id, session.family_id, session.refresh_expires_at, session.consumed_at, session.attempt_digest,
       family.revoked_at
FROM public.identity_sessions AS session
JOIN public.identity_families AS family ON family.id = session.family_id
WHERE session.refresh_digest = $1
FOR UPDATE OF family, session;

-- name: ConsumeIdentityRefresh :exec
UPDATE public.identity_sessions SET consumed_at = $2, attempt_digest = $3 WHERE id = $1;

-- name: CreateIdentityRefreshReplay :exec
INSERT INTO public.identity_refresh_replays (parent_id, child_id, family_id, attempt_digest, ciphertext, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: FindIdentityRefreshReplay :one
SELECT replay.child_id, replay.ciphertext
FROM public.identity_refresh_replays AS replay
JOIN public.identity_sessions AS child ON child.id = replay.child_id
WHERE replay.parent_id = sqlc.arg(parent_id)
  AND replay.expires_at > sqlc.arg(now)::timestamptz
  AND child.consumed_at IS NULL
  AND child.access_expires_at > sqlc.arg(now)::timestamptz
  AND child.refresh_expires_at > sqlc.arg(now)::timestamptz;

-- name: IdentityRefreshKeyInUse :one
SELECT EXISTS (
    SELECT 1 FROM public.identity_refresh_replays
    WHERE family_id = sqlc.arg(family_id)
      AND attempt_digest = sqlc.arg(attempt_digest)
      AND expires_at > sqlc.arg(now)::timestamptz
);

-- name: DeleteIdentityReplayForFamily :exec
DELETE FROM public.identity_refresh_replays WHERE family_id = $1;

-- name: DeleteIdentityReplaysForAccount :exec
DELETE FROM public.identity_refresh_replays AS replay
USING public.identity_families AS family
WHERE replay.family_id = family.id AND family.account_id = $1;

-- name: RevokeIdentityFamily :exec
UPDATE public.identity_families SET revoked_at = $2, device_id = NULL
WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeIdentityFamiliesForAccount :exec
UPDATE public.identity_families SET revoked_at = $2, device_id = NULL
WHERE account_id = $1 AND revoked_at IS NULL;

-- name: ReadIdentityProfile :one
SELECT account.id, account.display_name, account.locale, account.status, account.usage_intent,
       EXISTS (SELECT 1 FROM public.responder_profiles r WHERE r.user_id = account.id)::boolean AS has_responder_profile,
       EXISTS (SELECT 1 FROM public.responder_profiles r WHERE r.user_id = account.id
               AND (r.verification_status = 'approved' OR
                    (r.ordinary_access AND r.verification_status <> 'suspended')))::boolean AS is_responder
FROM public.identity_accounts AS account
JOIN public.identity_families AS family ON family.account_id = account.id
JOIN public.identity_sessions AS session ON session.family_id = family.id
WHERE session.access_digest = sqlc.arg(access_digest)
  AND session.access_expires_at > sqlc.arg(now)::timestamptz
  AND family.revoked_at IS NULL
  AND account.status = 'active';

-- name: FindIdentityAccessOwner :one
SELECT family.account_id
FROM public.identity_sessions AS session
JOIN public.identity_families AS family ON family.id = session.family_id
WHERE session.access_digest = $1;

-- name: CheckIdentityAccess :one
SELECT family.id
FROM public.identity_families AS family
JOIN public.identity_sessions AS session ON session.family_id = family.id
WHERE session.access_digest = sqlc.arg(access_digest)
  AND session.access_expires_at > sqlc.arg(now)::timestamptz
  AND family.revoked_at IS NULL;

-- name: UpdateIdentityProfile :one
UPDATE public.identity_accounts
SET display_name = COALESCE(sqlc.narg(display_name), display_name),
    locale = COALESCE(sqlc.narg(locale), locale)
WHERE id = sqlc.arg(id)
RETURNING id, display_name, locale, status, usage_intent,
          EXISTS (SELECT 1 FROM public.responder_profiles r WHERE r.user_id = identity_accounts.id)::boolean AS has_responder_profile,
          EXISTS (SELECT 1 FROM public.responder_profiles r WHERE r.user_id = identity_accounts.id
                  AND (r.verification_status = 'approved' OR
                    (r.ordinary_access AND r.verification_status <> 'suspended')))::boolean AS is_responder;

-- name: DeleteExpiredIdentityReplays :exec
DELETE FROM public.identity_refresh_replays WHERE expires_at <= statement_timestamp();

-- name: DeleteExpiredIdentityChallenges :exec
DELETE FROM public.identity_challenges WHERE expires_at <= statement_timestamp();

-- name: DeleteExpiredIdentityRateEvents :exec
DELETE FROM public.identity_rate_events WHERE created_at <= statement_timestamp() - interval '1 hour';

-- name: DeleteExpiredIdentitySessions :exec
DELETE FROM public.identity_sessions
WHERE refresh_expires_at <= statement_timestamp() - interval '1 minute';

-- name: DeleteEmptyIdentityFamilies :exec
DELETE FROM public.identity_families AS family
WHERE NOT EXISTS (
    SELECT 1 FROM public.identity_sessions AS session WHERE session.family_id = family.id
);

-- name: ReadDeletionAddress :one
SELECT email, locale FROM public.identity_accounts WHERE id = $1;

-- name: LockWebDeletionRecipient :one
SELECT id FROM public.identity_accounts
WHERE email = $1 AND status IN ('active', 'suspended')
FOR NO KEY UPDATE;

-- name: LockDeletionProofOwner :one
SELECT a.id FROM public.identity_accounts a
JOIN public.identity_challenges c ON c.deletion_account_id = a.id AND c.email = a.email
WHERE c.id = sqlc.arg(challenge_id) AND c.purpose = sqlc.arg(purpose) AND a.status IN ('active', 'suspended')
  AND (sqlc.narg(expected_account)::uuid IS NULL OR a.id = sqlc.narg(expected_account)::uuid)
FOR NO KEY UPDATE OF a;

-- name: ReadDeletionRateDevice :one
SELECT family.device_id
FROM public.identity_sessions session
JOIN public.identity_families family ON family.id = session.family_id
WHERE session.access_digest = $1 AND session.access_expires_at > statement_timestamp()
  AND family.revoked_at IS NULL;

-- name: InvalidatePriorDeletionProof :exec
UPDATE public.identity_challenges
SET invalidated_at = sqlc.arg(invalidated_at)
WHERE email_key = sqlc.arg(email_key) AND purpose = sqlc.arg(purpose)
  AND consumed_at IS NULL AND invalidated_at IS NULL;
