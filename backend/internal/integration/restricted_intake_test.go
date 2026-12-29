package integration

import (
	"net/http"
	"testing"
)

func (f caseTestFixture) assertReporterReview(t *testing.T, id, owner, responseState, review string) {
	t.Helper()
	detail := f.api(http.MethodGet, "/cases/"+id, nil, owner, "")
	list := f.api(http.MethodGet, "/me/cases?scope=reported", nil, owner, "")
	assertCaseNoStore(t, detail)
	assertCaseNoStore(t, list)
	page := decode[casePage[caseObject]](t, list, http.StatusOK)
	if len(page.Items) != 1 || page.Next != nil {
		t.Fatal("expected only the reporter's synthetic case")
	}
	for _, item := range []caseObject{decode[caseObject](t, detail, http.StatusOK), page.Items[0]} {
		_, present := item["coordination_review"]
		if caseString(item, "id") != id || caseString(item, "response_state") != responseState ||
			present != (review != "") || caseString(item, "coordination_review") != review {
			t.Fatalf("reporter detail and list must agree on response %q and review %q", responseState, review)
		}
	}
}

func (f caseTestFixture) reviewTask(t *testing.T, admin staffAuthFixture, staff staffCredentials, id, kind, state string) string {
	t.Helper()
	path := "/operator-tasks?kind=" + kind + "&state=" + state
	reply := admin.staff(http.MethodGet, path, nil, staff, "")
	assertCaseNoStore(t, reply)
	page := decode[casePage[caseObject]](t, reply, http.StatusOK)
	if len(page.Items) != 1 || page.Next != nil {
		t.Fatalf("expected one scoped %s task in state %s", kind, state)
	}
	task := page.Items[0]
	assertCaseFields(t, task, "id", "region_id", "kind", "case_id", "created_at", "due_at", "state")
	if caseString(task, "case_id") != id || caseString(task, "region_id") != f.regionID ||
		caseString(task, "kind") != kind || caseString(task, "state") != state || caseString(task, "id") == "" {
		t.Fatal("operator task did not match the case, region and requested filters")
	}
	return caseString(task, "id")
}

func testRestrictedIntake(t *testing.T) {
	f := newCaseTestFixture(t, true)
	f.checkRestrictedIntake(t, nil)
}

func testRestrictedIntakeWithPhoto(t *testing.T) {
	f := newPhotoFixture(t)
	f.checkRestrictedIntake(t, func(id, owner, other string) {
		photo := f.readyPhoto(t, id, owner)
		wantError(t, f.openPhoto(photo, other, "preview", true), http.StatusNotFound, "NOT_FOUND")
		wantError(t, f.openPhoto(photo, other, "processed", true), http.StatusNotFound, "NOT_FOUND")
	})
}

func (f caseTestFixture) checkRestrictedIntake(t *testing.T, attach func(id, owner, other string)) {
	t.Helper()
	admin, staff := f.moderationStaff(t)
	owner, access := f.reporter(t)
	body, key := f.publication(t), newID(t)
	body.Situation = "suspected_cruelty"
	other := f.newAssignmentResponder(t, body.Location)
	create := func() response { return f.createCase(body, access, key) }

	if attach == nil {
		t.Run("a late receipt failure rolls back the task with the submission", func(t *testing.T) {
			f.failRestrictedReceipt(t)
			before := f.caseTableCounts(t)
			wantError(t, create(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
			if f.caseTableCounts(t) != before {
				t.Fatal("failed restricted publication left partial case data")
			}
			assertCleanupDB(t, f, "failed publication left an operator task",
				`SELECT NOT EXISTS (SELECT 1 FROM public.operator_tasks WHERE region_id=$1)`, f.regionID)
		})
	}

	// The case reaches Staff even with no operator hours configured. A photo
	// can only be attached to a committed case, independently of dispatch.
	first := create()
	item := f.assertPublished(t, first, owner, body)
	if item.PublicPoint != nil || caseString(decode[caseObject](t, first, http.StatusCreated), "coordination_review") != "restricted_review" {
		t.Fatal("restricted publication should omit the public point and show the reporter's review status")
	}
	task := f.reviewTask(t, admin, staff, item.ID, "restricted_review", "open")
	if attach != nil {
		attach(item.ID, access, other.access)
	}
	job := f.dispatchNotice(t, item.ID, "created", 1)
	assertCleanupDB(t, f, "restricted intake entered matching or retained a public point", `
		SELECT NOT EXISTS (SELECT 1 FROM public.current_dispatch_jobs WHERE id=$1)
			AND EXISTS (SELECT 1 FROM public.case_locations WHERE case_id=$2 AND public_position IS NULL)`, job, item.ID)
	lease := f.claimNotice(t, job)
	f.processNotice(t, lease)
	f.processNotice(t, lease)
	f.assertNoticeJob(t, job, "superseded", 1, 0)
	for _, replay := range []response{create(), f.createCase(body, access, newID(t))} {
		got := decode[publishedCase](t, replay, http.StatusCreated)
		if got.ID != item.ID || got.PublicPoint != nil || got.Response != "not_evaluated" ||
			caseString(decode[caseObject](t, replay, http.StatusCreated), "coordination_review") != "restricted_review" {
			t.Fatal("publication replay changed the case or lost its restricted review")
		}
		if (attach == nil && len(got.Media) != 0) || (attach != nil && len(got.Media) != 1) {
			t.Fatal("replay did not preserve the reporter's current attachment list")
		}
	}
	f.assertCaseCount(t, owner, 1)
	f.assertReporterReview(t, item.ID, access, "not_evaluated", "restricted_review")
	for _, token := range []string{"", other.access} {
		wantError(t, f.api(http.MethodGet, "/cases/"+item.ID, nil, token, ""), http.StatusNotFound, "NOT_FOUND")
	}
	public := decode[casePage[caseObject]](t, f.api(http.MethodGet, "/cases?region_id="+f.regionID, nil, "", ""), http.StatusOK)
	if len(public.Items) != 0 || public.Next != nil {
		t.Fatal("restricted intake appeared in the public list")
	}
	responderTestFixture{caseTestFixture: f}.assertEligibleRespondersCases(t, other.access)
	assertInbox(t, f.inbox(other.access, ""))
	effects := f.readTaskResolutionEffects(t, task)
	if effects.tasks != 1 || effects.responseState != "" || effects.resolvedAt != "" || effects.inbox != 0 || effects.jobs != 1 ||
		f.reviewTask(t, admin, staff, item.ID, "restricted_review", "open") != task {
		t.Fatal("dispatch or replay changed the original review or started normal matching")
	}

	path := "/operator-tasks/" + task + "/resolve"
	reason := map[string]string{"reason": "DEMO reviewed restricted intake"}
	outside := f
	outside.regionID = admin.staffRegion(t)
	_, foreign := outside.moderationStaff(t)
	wantError(t, admin.staff(http.MethodPost, path, reason, foreign, newID(t)), http.StatusNotFound, "NOT_FOUND")
	resolveKey := newID(t)
	for range 2 {
		admin.staff(http.MethodPost, path, reason, staff, resolveKey).want(t, http.StatusOK)
	}
	create().want(t, http.StatusCreated)
	after := f.readTaskResolutionEffects(t, task)
	if after.tasks != 1 || after.receipts != 1 || after.audits != 1 || after.resolvedAt == "" ||
		f.reviewTask(t, admin, staff, item.ID, "restricted_review", "resolved") != task {
		t.Fatal("acknowledgement replay should keep one resolved restricted task")
	}
	f.assertReporterReview(t, item.ID, access, "not_evaluated", "restricted_review")
}

func (f caseTestFixture) failRestrictedReceipt(t *testing.T) {
	t.Helper()
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_restricted_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM public.cases c JOIN public.operator_tasks task ON task.case_id=c.id AND task.region_id=c.region_id
				JOIN public.case_events e ON e.case_id=c.id AND e.type='created'
				JOIN public.outbox_jobs j ON j.event_id=e.id AND j.kind='evaluate_case_dispatch'
				WHERE c.id=NEW.case_id AND c.visibility='restricted' AND task.kind='restricted_review' AND task.resolved_at IS NULL
			) THEN
				RAISE EXCEPTION 'DEMO late restricted receipt failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_restricted_receipt()") })
	f.caseDDL(t, `CREATE TRIGGER demo_fail_restricted_receipt BEFORE INSERT ON public.idempotency_records
		FOR EACH ROW WHEN (NEW.operation='case.create') EXECUTE FUNCTION public.demo_fail_restricted_receipt()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_restricted_receipt ON public.idempotency_records") })
}
