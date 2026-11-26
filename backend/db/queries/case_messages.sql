-- name: LockMessageCaseForRead :one
SELECT c.id
FROM public.cases c JOIN public.service_regions r ON r.id = c.region_id
WHERE c.id = $1
FOR SHARE OF c, r;

-- name: ReadCaseMessageGrant :one
SELECT (c.author_id = sqlc.arg(actor_id)::uuid
        AND (c.closed_at IS NULL OR c.closed_at > statement_timestamp() - interval '90 days'))::boolean AS reporter,
       a.id AS assignment_id, a.responder_id, c.chat_moderation_revision
FROM public.cases c
LEFT JOIN public.case_assignments a ON a.case_id = c.id AND a.ended_at IS NULL
    AND c.status IN ('accepted', 'in_progress')
    -- Match eligibility only for the assignment on this conversation.
    AND EXISTS (SELECT 1 FROM public.responder_case_matches m
        WHERE m.case_id = sqlc.arg(case_id)::uuid AND m.responder_id = a.responder_id
        OFFSET 0)
WHERE c.id = sqlc.arg(case_id)::uuid AND c.visibility <> 'hidden';

-- name: ReadCaseMessagesBefore :many
SELECT id, sender_id, plain_text, sent_at, assignment_id
FROM public.case_message_history
WHERE case_id = sqlc.arg(case_id)::uuid
    AND (sqlc.arg(staff_history)::boolean OR moderation_state = 'visible')
    AND (sqlc.narg(assignment_id)::uuid IS NULL OR assignment_id = sqlc.narg(assignment_id)::uuid)
    AND (NOT sqlc.arg(reporter_history)::boolean OR reporter_visible)
    AND (sqlc.narg(cursor_time)::timestamptz IS NULL
        OR (sent_at, id) < (sqlc.narg(cursor_time)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY sent_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: ReadCaseMessagesAfter :many
SELECT id, sender_id, plain_text, sent_at, assignment_id
FROM public.case_message_history
WHERE case_id = sqlc.arg(case_id)::uuid
    AND (sqlc.arg(staff_history)::boolean OR moderation_state = 'visible')
    AND (sqlc.narg(assignment_id)::uuid IS NULL OR assignment_id = sqlc.narg(assignment_id)::uuid)
    AND (NOT sqlc.arg(reporter_history)::boolean OR reporter_visible)
    AND (sqlc.narg(cursor_time)::timestamptz IS NULL
        OR (sent_at, id) > (sqlc.narg(cursor_time)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY sent_at, id
LIMIT sqlc.arg(page_size);

-- name: FindMessageRequest :one
SELECT case_id, command_digest, message_id FROM public.idempotency_records
WHERE account_id = $1 AND operation = 'case.message' AND key_digest = $2 AND expires_at > clock_timestamp();

-- name: RecordMessageRequest :exec
INSERT INTO public.idempotency_records (account_id, operation, key_digest, command_digest, case_id, message_id, expires_at)
VALUES ($1, 'case.message', $2, $3, $4, $5, clock_timestamp() + interval '24 hours')
ON CONFLICT (account_id, operation, key_digest) DO UPDATE SET
    command_digest = EXCLUDED.command_digest, case_id = EXCLUDED.case_id,
    message_id = EXCLUDED.message_id, expires_at = EXCLUDED.expires_at
WHERE idempotency_records.expires_at <= clock_timestamp();

-- name: FindCaseMessage :one
SELECT id, sender_id, plain_text, sent_at, assignment_id, command_digest, moderation_state
FROM public.case_messages
WHERE case_id = $1 AND sender_id = $2 AND client_message_id = $3;

-- name: InsertCaseMessage :one
WITH msg AS (
    SELECT gen_random_uuid() AS id,
        greatest(clock_timestamp(), (SELECT max(sent_at) FROM public.case_messages
            WHERE case_id = sqlc.arg(case_id)::uuid) + interval '1 microsecond') AS sent_at
), event AS (
    INSERT INTO public.case_events (case_id, sequence, type, actor_id, visibility_class, safe_payload, created_at, assignment_id)
    SELECT sqlc.arg(case_id)::uuid,
        (SELECT coalesce(max(sequence), 0) + 1 FROM public.case_events WHERE case_id = sqlc.arg(case_id)::uuid),
        'message_sent', sqlc.arg(sender_id)::uuid, 'staff', jsonb_build_object('message_id', msg.id),
        msg.sent_at, sqlc.arg(assignment_id)::uuid
    FROM msg
    RETURNING id
)
INSERT INTO public.case_messages (id, case_id, assignment_id, event_id, sender_id, client_message_id, command_digest, plain_text, sent_at)
SELECT msg.id, sqlc.arg(case_id)::uuid, sqlc.arg(assignment_id)::uuid, event.id, sqlc.arg(sender_id)::uuid,
    sqlc.arg(client_message_id)::uuid, sqlc.arg(command_digest)::bytea, sqlc.arg(plain_text)::text, msg.sent_at
FROM msg, event
RETURNING id, sender_id, plain_text, sent_at, assignment_id, event_id;

-- name: LockMessageSender :exec
SELECT pg_advisory_xact_lock(sqlc.arg(lock_id)::bigint);

-- name: MessageRateWindowStart :one
SELECT sent_at FROM public.case_messages
WHERE sender_id = sqlc.arg(sender_id)::uuid
    AND sent_at > sqlc.arg(window_start)::timestamptz
ORDER BY sent_at DESC
LIMIT 1 OFFSET sqlc.arg(event_offset)::int;
