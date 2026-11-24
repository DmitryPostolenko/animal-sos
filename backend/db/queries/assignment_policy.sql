-- name: LockResponderAssignedCases :many
SELECT c.id FROM public.cases c
JOIN public.case_assignments a ON a.case_id = c.id
WHERE a.responder_id = $1 AND a.ended_at IS NULL
ORDER BY c.id
FOR UPDATE OF c;

-- name: FindIncompatibleResponderAssignments :many
SELECT a.case_id, a.id AS assignment_id FROM public.case_assignments a
WHERE a.responder_id = sqlc.arg(responder_id)::uuid AND a.ended_at IS NULL
    AND a.case_id = ANY(sqlc.arg(locked_case_ids)::uuid[])
    AND NOT EXISTS (
        SELECT 1 FROM public.responder_case_matches m
        WHERE m.case_id = a.case_id AND m.responder_id = a.responder_id
    )
ORDER BY a.case_id;
