package integration

import (
	"net/http"
	"testing"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

type staffVisibilityState struct {
	Status     string `json:"status"`
	Visibility string `json:"visibility"`
	Moderation string `json:"moderation_state"`
	Version    int64  `json:"version"`
}

type caseVisibilityEffects struct {
	staffVisibilityState
	assignment, endReason, publicPosition string
	generation, events, jobs, handoffs    int
	receipts, writes, reads               int
}

func (f caseTestFixture) readCaseVisibilityEffects(t *testing.T, item string) caseVisibilityEffects {
	t.Helper()
	var e caseVisibilityEffects
	err := f.db.QueryRow(f.ctx, `
		SELECT c.status,c.visibility,c.moderation_state,c.version,c.dispatch_generation,
		       coalesce(ST_AsText(l.public_position::geometry),''),
		       coalesce((SELECT id::text FROM public.case_assignments WHERE case_id=c.id AND ended_at IS NULL),''),
		       coalesce((SELECT end_reason FROM public.case_assignments WHERE case_id=c.id ORDER BY started_at DESC LIMIT 1),''),
		       (SELECT count(*) FROM public.case_events WHERE case_id=c.id),
		       (SELECT count(*) FROM public.outbox_jobs j JOIN public.case_events ev ON j.event_id=ev.id WHERE ev.case_id=c.id),
		       (SELECT count(*) FROM public.operator_tasks WHERE case_id=c.id AND kind='assignment_handoff'),
		       (SELECT count(*) FROM public.staff_directory_requests WHERE result_id=c.id AND operation='moderate_case'),
		       (SELECT count(*) FROM public.staff_audit_events WHERE target_id=c.id AND target_type='case' AND action='moderate'),
		       (SELECT count(*) FROM public.staff_audit_events WHERE target_id=c.id AND target_type='case' AND action='read_private')
		FROM public.cases c JOIN public.case_locations l ON l.case_id=c.id WHERE c.id=$1
	`, item).Scan(&e.Status, &e.Visibility, &e.Moderation, &e.Version, &e.generation, &e.publicPosition,
		&e.assignment, &e.endReason, &e.events, &e.jobs, &e.handoffs, &e.receipts, &e.writes, &e.reads)
	if err != nil {
		t.Fatalf("could not read the synthetic visibility state: %v", err)
	}
	return e
}

func (f caseTestFixture) failLateCaseVisibilityAudit(t *testing.T) {
	t.Helper()
	// Fail only after the hide writes, including the earlier moderation
	// audit and Staff receipt, are visible inside the same transaction.
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_case_visibility_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.cases c JOIN public.case_locations l ON l.case_id=c.id
				JOIN public.case_assignments a ON a.case_id=c.id
				JOIN public.case_events released ON released.case_id=c.id AND released.assignment_id=a.id AND released.type='assignment_released'
				JOIN public.case_events moderated ON moderated.case_id=c.id AND moderated.type='case_moderated'
				JOIN public.operator_tasks task ON task.case_id=c.id AND task.dispatch_generation=c.dispatch_generation
				JOIN public.staff_directory_requests q ON q.result_id=c.id AND q.actor_id=NEW.actor_id
				JOIN public.staff_audit_events audit ON audit.target_id=c.id AND audit.actor_id=q.actor_id
				WHERE c.id=NEW.target_id AND c.status='open' AND c.visibility='hidden' AND c.version=5
				  AND l.public_position IS NULL AND a.ended_at IS NOT NULL AND a.end_reason='case_visibility_moderated'
				  AND moderated.actor_id=NEW.actor_id AND moderated.created_at=c.updated_at
				  AND task.kind='assignment_handoff' AND task.resolved_at IS NULL
				  AND q.operation='moderate_case' AND audit.action='moderate' AND audit.target_type='case'
				  AND audit.reason='DEMO operator handoff'
				  AND (SELECT count(*) FROM public.outbox_jobs j
				       WHERE j.event_id=released.id AND j.kind IN ('case_assignment_released','evaluate_case_dispatch'))=2
			) THEN
				RAISE EXCEPTION 'DEMO late case visibility audit failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_case_visibility_audit()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_case_visibility_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN (NEW.action='read_private' AND NEW.target_type='case')
		EXECUTE FUNCTION public.demo_fail_case_visibility_audit()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_case_visibility_audit ON public.staff_audit_events") })
}

func testRestrictedOrdinaryAssignment(t *testing.T) {
	f := newCaseTestFixture(t, true)
	admin, staff := f.moderationStaff(t)
	owner, ownerAccess := f.reporter(t)
	helper, helperAccess := f.reporter(t)
	body := f.publication(t)
	body.Animal, body.Situation, body.Urgency = "dog", "injured", "standard"
	body.Observations = []string{"visible_injury"}
	f.api(http.MethodPost, pilotOnboardingPath, map[string]any{
		"usage_intent": "offer_help", "region_id": f.regionID, "radius_m": 2000, "availability": "available",
		"area_center": geo.Point{Lat: body.Location.Lat, Lon: body.Location.Lon},
	}, helperAccess, newID(t)).want(t, http.StatusOK)
	item := f.assertPublished(t, f.createCase(body, ownerAccess, newID(t)), owner, body)
	path := "/cases/" + item.ID
	assignment := assertPrivateAssignmentResponse(t, f.assignmentCommand(path+"/claim", nil, helperAccess, newID(t), 1), item, helper, 2)
	f.api(http.MethodGet, path+"/messages", nil, helperAccess, "").want(t, http.StatusOK)

	update := func(action string, version int) staffVisibilityState {
		t.Helper()
		body := map[string]string{"action": action, "reason": "DEMO characterize ordinary responder visibility"}
		return decode[staffVisibilityState](t, admin.staffLifecycleCommand(path+"/moderation", body, staff, newID(t), version), http.StatusOK)
	}
	restricted := update("restrict", 2)
	if restricted.Status != "accepted" || restricted.Visibility != "restricted" || restricted.Version != 3 ||
		f.readCaseVisibilityEffects(t, item.ID).assignment != assignment {
		t.Fatal("restrict did not hold the ordinary assignment")
	}
	// Existing ordinary matching requires listed visibility even for the
	// current assignee. Preserve this gap; do not change access policy here.
	wantError(t, f.api(http.MethodGet, path, nil, helperAccess, ""), http.StatusNotFound, "NOT_FOUND")
	wantError(t, f.api(http.MethodGet, path+"/messages", nil, helperAccess, ""), http.StatusNotFound, "NOT_FOUND")
	restored := update("restore", 3)
	if restored.Status != "accepted" || restored.Visibility != "listed" || restored.Version != 4 {
		t.Fatal("restore did not keep the ordinary assignment")
	}
	if got := assertPrivateAssignmentResponse(t, f.api(http.MethodGet, path, nil, helperAccess, ""), item, helper, 4); got != assignment {
		t.Fatal("restore replaced the ordinary assignment instead of restoring access")
	}
	f.api(http.MethodGet, path+"/messages", nil, helperAccess, "").want(t, http.StatusOK)
}
