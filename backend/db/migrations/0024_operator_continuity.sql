-- Operator attention is independent of photo processing, staff hours and delivery.
ALTER TABLE public.operator_tasks
    DROP CONSTRAINT operator_tasks_kind_check,
    DROP CONSTRAINT operator_tasks_check,
    ADD CONSTRAINT operator_tasks_kind_check CHECK (kind IN (
        'no_candidates', 'no_response', 'stalled', 'assignment_handoff', 'account_deletion_review',
        'restricted_review', 'assignment_hold', 'voluntary_release')),
    ADD CONSTRAINT operator_tasks_check CHECK (
        (kind IN ('stalled', 'assignment_hold') AND activity_version > 0) OR
        (kind NOT IN ('stalled', 'assignment_hold') AND activity_version = 0)
    );

CREATE INDEX outbox_jobs_missed_dispatch ON public.outbox_jobs (event_id)
WHERE kind = 'evaluate_case_dispatch' AND status = 'superseded'
  AND last_error_code = 'DISPATCH_REGION_DISABLED';

-- Replacement may leave the case accepted without changing visibility.
CREATE FUNCTION public.retire_assignment_hold() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.operator_tasks SET resolved_at = statement_timestamp()
    WHERE case_id = NEW.case_id AND kind = 'assignment_hold' AND resolved_at IS NULL;
    RETURN NEW;
END
$$;
CREATE TRIGGER retire_assignment_hold AFTER UPDATE OF ended_at ON public.case_assignments
FOR EACH ROW WHEN (OLD.ended_at IS NULL AND NEW.ended_at IS NOT NULL)
EXECUTE FUNCTION public.retire_assignment_hold();

-- A release notice survives a fast claim. A hold is tied to the assignment
-- and cannot be dismissed by a queue acknowledgement or a progress update.
CREATE OR REPLACE FUNCTION public.retire_case_operator_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.operator_tasks SET resolved_at = statement_timestamp()
    WHERE case_id = NEW.id AND resolved_at IS NULL AND (
        (kind = 'assignment_handoff' AND (NEW.closed_at IS NOT NULL
            OR (NEW.status IN ('accepted', 'in_progress') AND NEW.visibility <> 'hidden')))
        OR (kind = 'assignment_hold' AND (NEW.visibility <> 'restricted'
            OR NEW.status NOT IN ('accepted', 'in_progress') OR NEW.closed_at IS NOT NULL))
        OR (kind = 'voluntary_release' AND (NEW.closed_at IS NOT NULL
            OR NEW.visibility = 'hidden' OR region_id <> NEW.region_id))
        OR (kind NOT IN ('assignment_handoff', 'assignment_hold', 'voluntary_release') AND (
            dispatch_generation <> NEW.dispatch_generation OR NEW.visibility = 'hidden'
            OR (kind = 'restricted_review' AND (NEW.visibility <> 'restricted' OR NEW.status <> 'open'))
            OR (kind IN ('no_candidates', 'no_response') AND NEW.status <> 'open')
            OR (kind = 'stalled' AND (NEW.status NOT IN ('accepted', 'in_progress') OR activity_version <> NEW.version))
        ))
    );
    RETURN NEW;
END
$$;

-- Use the same current grant as private case reads. A qualified assignee
-- who retains access needs no hold. Include existing live cases on upgrade.
CREATE FUNCTION public.queue_restricted_coordination(target uuid) RETURNS void LANGUAGE sql AS $$
    INSERT INTO public.operator_tasks (region_id, case_id, kind, dispatch_generation, activity_version, due_at)
    SELECT c.region_id, c.id, CASE WHEN c.status = 'open' THEN 'restricted_review' ELSE 'assignment_hold' END,
           c.dispatch_generation, CASE WHEN c.status = 'open' THEN 0 ELSE c.version END, statement_timestamp()
    FROM public.cases c
    WHERE c.id = target AND c.visibility = 'restricted' AND c.closed_at IS NULL
      AND c.deletion_requested_at IS NULL AND c.private_data_erased_at IS NULL
      AND (c.status = 'open' OR (c.status IN ('accepted', 'in_progress') AND EXISTS (
          SELECT 1 FROM public.case_assignments a
          WHERE a.case_id = c.id AND a.ended_at IS NULL
            AND NOT EXISTS (SELECT 1 FROM public.responder_case_matches m
                            WHERE m.case_id = a.case_id AND m.responder_id = a.responder_id)
      )))
      AND NOT EXISTS (SELECT 1 FROM public.operator_tasks t WHERE t.case_id = c.id
          AND t.kind = 'assignment_hold' AND t.resolved_at IS NULL)
    ON CONFLICT (case_id, dispatch_generation, kind, activity_version) DO NOTHING;
$$;

CREATE FUNCTION public.observe_restricted_coordination() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- A release already has its own handoff or notice in the same transaction.
    IF TG_OP = 'INSERT' OR OLD.visibility <> 'restricted'
       OR (NEW.status = 'open' AND OLD.status NOT IN ('accepted', 'in_progress')
           AND NEW.dispatch_generation <> OLD.dispatch_generation) THEN
        PERFORM public.queue_restricted_coordination(NEW.id);
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER observe_restricted_coordination
AFTER INSERT OR UPDATE OF visibility, dispatch_generation, status ON public.cases
FOR EACH ROW WHEN (NEW.visibility = 'restricted')
EXECUTE FUNCTION public.observe_restricted_coordination();

DO $$
BEGIN
    PERFORM public.queue_restricted_coordination(c.id) FROM public.cases c
    WHERE c.visibility = 'restricted' AND c.closed_at IS NULL AND c.deletion_requested_at IS NULL;
END
$$;
