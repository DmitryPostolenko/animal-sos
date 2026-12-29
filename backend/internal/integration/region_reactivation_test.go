package integration

import (
	"fmt"
	"net/http"
	"testing"
)

type regionalDispatch struct{ id, job, reporter string }

// The regional stack runs with new reports disabled. Seed only the synthetic
// publication rows. Region changes go through Staff HTTP and processing uses
// the normal claim, delivery and acknowledgement transaction.
func (f caseTestFixture) seedRegionalDispatch(t *testing.T) regionalDispatch {
	t.Helper()
	item := regionalDispatch{newID(t), newID(t), f.moderationAccount(t, "active")}
	f.exec(t, `WITH item AS (
		INSERT INTO public.cases (id,author_id,client_request_id,create_digest,ugc_rules_version,region_id,
			animal_type,situation,observations,urgency,visibility,observed_at,created_at,updated_at)
		VALUES ($1,$2,gen_random_uuid(),decode(repeat('00',32),'hex'),'DEMO',$3,
			'dog','injured',ARRAY[]::text[],'urgent','listed',now(),now(),now())
		RETURNING id,author_id,region_id
	), location AS (
		INSERT INTO public.case_locations(case_id,exact_position,source,updated_at)
		SELECT c.id,ST_Centroid(r.polygon)::geography,'manual',now()
		FROM item c JOIN public.service_regions r ON r.id=c.region_id
	), event AS (
		INSERT INTO public.case_events(case_id,sequence,type,actor_id,visibility_class,created_at)
		SELECT id,1,'created',author_id,'public',now() FROM item RETURNING id
	)
	INSERT INTO public.outbox_jobs(id,event_id,kind,dedup_key,dispatch_generation,available_at)
	SELECT $4,id,'evaluate_case_dispatch','evaluate_case_dispatch:'||id::text,1,now() FROM event`,
		item.id, item.reporter, f.regionID, item.job)
	return item
}

func (f staffAuthFixture) testRegionReactivation(t *testing.T, admin staffCredentials) {
	c := caseTestFixture{fixture: f.fixture, regionID: f.staffRegion(t)}
	f.exec(t, "UPDATE public.service_regions SET enabled=true WHERE id=$1", c.regionID)
	t.Cleanup(func() { f.exec(t, "UPDATE public.service_regions SET enabled=false WHERE id=$1", c.regionID) })
	patch := func(enabled bool, key string) response {
		return f.staff(http.MethodPatch, "/regions/"+c.regionID, map[string]any{
			"enabled": enabled, "reason": regionalFixtureReason,
		}, admin, key)
	}
	recipient, blocked := c.moderationAccount(t, "active"), c.moderationAccount(t, "active")
	for _, id := range []string{recipient, blocked} {
		c.seedApprovedAssignmentResponder(t, id, publicationLocation{Lat: 0.5, Lon: 0.5})
	}
	target := c.seedRegionalDispatch(t)
	f.exec(t, "INSERT INTO public.user_blocks(blocker_id,blocked_user_id) VALUES ($1,$2)", target.reporter, blocked)
	// Preserve the two unrelated prior failures across the interrupted attempt.
	f.exec(t, "UPDATE public.outbox_jobs SET attempts=2 WHERE id=$1", target.job)
	original := c.claimNotice(t, target.job)
	controls := map[string]regionalDispatch{}
	for _, name := range []string{"closed", "stale", "restricted", "assigned", "outside", "inactive", "deleting", "observed", "delivered", "unrelated", "pending", "leased"} {
		controls[name] = c.seedRegionalDispatch(t)
	}
	f.exec(t, "UPDATE public.outbox_jobs SET available_at=now()+interval '1 day' WHERE id=$1", controls["pending"].job)
	held := c.claimNotice(t, controls["leased"].job)
	// A generic supersession must never become evidence of a regional outage.
	f.exec(t, "UPDATE public.cases SET visibility='restricted' WHERE id=$1", controls["unrelated"].id)
	c.deliverNotice(t, controls["unrelated"].job)
	f.exec(t, "UPDATE public.cases SET visibility='listed' WHERE id=$1", controls["unrelated"].id)

	patch(false, newID(t)).want(t, http.StatusOK)
	c.processNotice(t, original)
	c.assertNoticeJob(t, target.job, "superseded", 3, 0)
	before := c.readCaseOutboxRequeueEffects(t, target.job)
	if before.errorCode != "DISPATCH_REGION_DISABLED" || before.isCurrentDispatch {
		t.Fatal("disabled dispatch did not retain its specific cause")
	}
	for name, control := range controls {
		switch name {
		case "pending", "leased", "unrelated":
			continue
		}
		c.deliverNotice(t, control.job)
		if c.readCaseOutboxRequeueEffects(t, control.job).errorCode != "DISPATCH_REGION_DISABLED" {
			t.Fatalf("expected a missed dispatch before changing %s", name)
		}
	}
	page := decode[regionalPage[caseObject]](t, f.staff(http.MethodGet,
		"/jobs?kind=dispatch&state=cancelled&region_id="+c.regionID, nil, admin, ""), http.StatusOK)
	if len(page.Items) != len(controls)-1 {
		t.Fatal("unexpected number of retired dispatches")
	}
	for _, job := range page.Items {
		if caseString(job, "last_safe_error") != "GRANT_OR_EVENT_STALE" {
			t.Fatal("staff jobs exposed a private dispatch marker")
		}
	}
	// Eligibility must still hold when coverage returns.
	f.exec(t, "UPDATE public.cases SET status='cancelled',cancel_reason='withdrawn',closed_at=now() WHERE id=$1", controls["closed"].id)
	f.exec(t, "UPDATE public.cases SET dispatch_generation=2 WHERE id=$1", controls["stale"].id)
	f.exec(t, "UPDATE public.cases SET visibility='restricted' WHERE id=$1", controls["restricted"].id)
	f.exec(t, "INSERT INTO public.case_assignments(case_id,responder_id,started_at) VALUES ($1,$2,now())", controls["assigned"].id, recipient)
	f.exec(t, "UPDATE public.case_locations SET exact_position=ST_Translate(exact_position::geometry,2,2)::geography WHERE case_id=$1", controls["outside"].id)
	f.exec(t, "UPDATE public.identity_accounts SET status='suspended' WHERE id=$1", controls["inactive"].reporter)
	f.exec(t, "UPDATE public.cases SET deletion_requested_at=now() WHERE id=$1", controls["deleting"].id)
	f.exec(t, "INSERT INTO public.case_response_observations(case_id,dispatch_generation,response_state) VALUES ($1,1,'no_candidates')", controls["observed"].id)
	f.exec(t, `INSERT INTO public.in_app_notifications(event_id,recipient_id,type,case_id)
		SELECT event_id,$2,'eligible_case_opened',$3 FROM public.outbox_jobs WHERE id=$1`, controls["delivered"].job, recipient, controls["delivered"].id)
	otherJobs := func(t *testing.T) string {
		t.Helper()
		var rows string
		if err := f.db.QueryRow(f.ctx, `SELECT string_agg(j.id::text||':'||j.xmin::text,',' ORDER BY j.id)
			FROM public.outbox_jobs j JOIN public.case_events e ON e.id=j.event_id
			JOIN public.cases c ON c.id=e.case_id
			WHERE c.region_id=$1 AND j.id<>$2 AND j.kind='evaluate_case_dispatch'`, c.regionID, target.job).Scan(&rows); err != nil {
			t.Fatal("could not inspect other dispatches")
		}
		return rows
	}
	untouched := otherJobs(t)
	key := newID(t)
	enable := func() response { return patch(true, key) }
	t.Run("late audit failure rolls back the region, matching and receipt", func(t *testing.T) {
		c.failReactivationAudit(t, target.job)
		wantError(t, enable(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if c.readCaseOutboxRequeueEffects(t, target.job) != before || otherJobs(t) != untouched {
			t.Fatal("failed activation committed a region or dispatch change")
		}
		f.assertRegionalAudit(t, admin, "region", c.regionID, c.regionID, 1)
	})
	// Holding a case must not block a region write and invert worker locks.
	holder := c.holdBlockCase(t, target.id)
	defer holder.Rollback(f.ctx)
	first, replay := race(enable)
	first.want(t, http.StatusOK)
	replay.want(t, http.StatusOK)
	if err := holder.Rollback(f.ctx); err != nil {
		t.Fatal("could not release the synthetic case lock")
	}
	f.assertRegionalAudit(t, admin, "region", c.regionID, c.regionID, 2)
	after := c.readCaseOutboxRequeueEffects(t, target.job)
	want := before
	want.status, want.errorCode, want.attempts, want.isCurrentDispatch, want.availableAt = "pending", "", 2, true, after.availableAt
	if after != want || otherJobs(t) != untouched {
		t.Fatal("activation changed the event, generation, prior retry budget or another dispatch")
	}
	// Verify readiness on the database clock before prioritizing our fixture
	// over unrelated jobs left by other suites on the same disposable stack.
	var ready bool
	if err := f.db.QueryRow(f.ctx, "SELECT available_at<=statement_timestamp() FROM public.outbox_jobs WHERE id=$1", target.job).Scan(&ready); err != nil || !ready {
		t.Fatal("reactivated dispatch was not due immediately")
	}
	retry := c.claimNotice(t, target.job)
	c.processNotice(t, original)
	c.assertNoticeJob(t, target.job, "leased", 3, 0)
	c.processNotice(t, retry)
	c.processNotice(t, retry)
	enable().want(t, http.StatusOK)
	c.assertNoticeJob(t, target.job, "done", 3, 1)
	c.noticeID(t, target.job, recipient)
	if otherJobs(t) != untouched {
		t.Fatal("replay changed other dispatches")
	}
	c.processNotice(t, held)
	c.assertNoticeJob(t, controls["leased"].job, "done", 1, 2)
}

func (f caseTestFixture) failReactivationAudit(t *testing.T, job string) {
	t.Helper()
	f.caseDDL(t, `CREATE FUNCTION public.demo_fail_reactivation_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (SELECT 1 FROM public.service_regions WHERE id=NEW.target_id AND enabled)
				AND EXISTS (SELECT 1 FROM public.outbox_jobs WHERE id=TG_ARGV[0]::uuid AND status='pending' AND attempts=2)
				AND (SELECT count(*) FROM public.staff_directory_requests
					WHERE result_id=NEW.target_id AND operation='update_region')=2 THEN
				RAISE EXCEPTION 'DEMO failed audit after matching resumed';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_reactivation_audit()") })
	f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_fail_reactivation_audit BEFORE INSERT ON public.staff_audit_events
		FOR EACH ROW WHEN (NEW.target_type='region' AND NEW.action='change_config' AND NEW.target_id='%s'::uuid)
		EXECUTE FUNCTION public.demo_fail_reactivation_audit('%s')`, f.regionID, job))
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_reactivation_audit ON public.staff_audit_events") })
}
