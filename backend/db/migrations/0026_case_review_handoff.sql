-- The staff queue reads case_review_requests, even after this outbox handoff
-- is done. Leave the review itself and all evidence of attempted delivery alone.
UPDATE public.outbox_jobs j
SET status = 'done'
FROM public.case_events e
JOIN public.cases c ON c.id = e.case_id AND c.author_id = e.actor_id
WHERE j.event_id = e.id
    AND j.kind IN ('case_cancel_requested', 'case_reopen_requested')
    AND j.kind = 'case_' || e.type AND j.dedup_key = j.kind || ':' || e.id::text
    AND j.status = 'pending' AND j.attempts = 0 AND j.last_error_code IS NULL
    AND j.lease_token IS NULL AND j.lease_until IS NULL AND j.dispatch_generation IS NULL
    AND j.available_at = e.created_at AND e.visibility_class = 'staff'
    AND e.assignment_id IS NULL AND e.private_note IS NULL AND e.safe_payload = '{}'::jsonb
    -- Older events have no review ID. Require a one-to-one match on the
    -- original transaction clock, reporter, case and review type.
    AND (
        SELECT count(*) = 1 AND bool_and(r.state IN ('queued', 'resolved') AND r.case_version <= c.version)
        FROM public.case_review_requests r
        WHERE r.case_id = e.case_id AND r.reporter_id = e.actor_id
            AND r.type = e.type AND r.created_at = e.created_at
    )
    AND NOT EXISTS (
        SELECT 1 FROM public.case_events other
        WHERE other.case_id = e.case_id AND other.actor_id = e.actor_id
            AND other.type = e.type AND other.created_at = e.created_at AND other.id <> e.id
    )
    AND NOT EXISTS (
        SELECT 1 FROM public.outbox_jobs sibling
        WHERE sibling.event_id = e.id AND sibling.id <> j.id
    );
