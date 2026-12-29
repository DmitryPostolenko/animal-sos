package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

func TestCaseAssignmentIntegration(t *testing.T) {
	if os.Getenv("ASOS_CASE_ASSIGNMENT") != "1" {
		t.Skip("requires the isolated Compose API, PostGIS and Mailpit services")
	}
	f := newCaseTestFixture(t, true)
	reporter, reporterAccess := f.reporter(t)
	body := f.publication(t)
	published := f.assertPublished(t, f.createCase(body, reporterAccess, newID(t)), reporter, body)
	path := "/cases/" + published.ID
	initial := assignmentFacts{Status: "open", Version: 1, DispatchGeneration: 1, Events: 1, Jobs: 1}
	f.assertAssignmentFacts(t, published.ID, initial)

	claim := func(access, key string, version int) response {
		return f.assignmentCommand(path+"/claim", nil, access, key, version)
	}
	owner := responderActor{id: reporter, access: reporterAccess}
	f.seedApprovedAssignmentResponder(t, owner.id, body.Location)
	blocked := f.newAssignmentResponder(t, body.Location)
	_, unverifiedAccess := f.reporter(t)
	f.api(http.MethodPost, responderApplicationPath, responderApplication{
		DisplayName: "DEMO Pending Responder", OrganizationName: "DEMO Organization",
		Contact:  responderContact{Type: "email", Value: responderTestContact},
		RegionID: f.regionID, Center: geo.Point{Lat: body.Location.Lat, Lon: body.Location.Lon}, Radius: 5000, AnimalTypes: []string{"dog"},
		RequestedCapabilities: []string{"basic_assistance"}, Availability: "available",
	}, unverifiedAccess, newID(t)).want(t, http.StatusCreated)
	f.exec(t, "INSERT INTO public.user_blocks (blocker_id, blocked_user_id) VALUES ($1, $2)", owner.id, blocked.id)
	t.Run("denies self claims, pending applicants and blocks without side effects", func(t *testing.T) {
		wantError(t, claim("", newID(t), initial.Version), http.StatusUnauthorized, "AUTH_REQUIRED")
		_, noProfileAccess := f.reporter(t)
		for _, access := range []string{owner.access, blocked.access, unverifiedAccess, noProfileAccess} {
			assertAssignmentError(t, claim(access, newID(t), initial.Version), http.StatusForbidden, "ACCESS_DENIED")
		}
		f.exec(t, "DELETE FROM public.user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2", owner.id, blocked.id)
		f.exec(t, "INSERT INTO public.user_blocks (blocker_id, blocked_user_id) VALUES ($1, $2)", blocked.id, owner.id)
		assertAssignmentError(t, claim(blocked.access, newID(t), initial.Version), http.StatusForbidden, "ACCESS_DENIED")
		f.exec(t, "DELETE FROM public.user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2", blocked.id, owner.id)
		f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "paused"}, blocked.access, newID(t)).want(t, http.StatusOK)
		assertAssignmentError(t, claim(blocked.access, newID(t), initial.Version), http.StatusForbidden, "ACCESS_DENIED")
		f.assertAssignmentFacts(t, published.ID, initial)
	})
	t.Run("a claim waiting for an eligibility change uses the committed decision", func(t *testing.T) {
		f.testConcurrentAssignmentSuspension(t, published.ID, blocked, initial)
	})

	const contenders = 20
	var actors [contenders]responderActor
	var keys [contenders]string
	for i := range actors {
		actors[i], keys[i] = f.newAssignmentResponder(t, body.Location), newID(t)
	}
	t.Run("an open case locked by another writer does not imply an assignment", func(t *testing.T) {
		tx := f.holdBlockCase(t, published.ID)
		defer tx.Rollback(f.ctx)
		reply := claim(actors[0].access, newID(t), initial.Version)
		wantError(t, reply, http.StatusConflict, "REQUEST_IN_PROGRESS")
		assertCaseNoStore(t, reply)
		f.assertAssignmentFacts(t, published.ID, initial)
	})
	t.Run("claim rolls back when the outbox insert fails", func(t *testing.T) {
		f.failAssignmentOutbox(t, "assigned")
		wantError(t, claim(actors[0].access, keys[0], initial.Version), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		f.assertAssignmentFacts(t, published.ID, initial)
	})

	var winner responderActor
	var claimKey, assignmentID string
	if !t.Run("twenty eligible accounts compete for one private award", func(t *testing.T) {
		var replies [contenders]response
		var group sync.WaitGroup
		start := make(chan struct{})
		for i, actor := range actors {
			group.Go(func() {
				<-start
				replies[i] = claim(actor.access, keys[i], initial.Version)
			})
		}
		close(start)
		group.Wait()
		wins := 0
		for i, reply := range replies {
			if reply.status == http.StatusOK {
				wins++
				winner, claimKey = actors[i], keys[i]
				assignmentID = assertPrivateAssignmentResponse(t, reply, published, winner.id, initial.Version+1)
				continue
			}
			assertAssignmentError(t, reply, http.StatusConflict, "CASE_ALREADY_ASSIGNED")
		}
		if wins != 1 {
			t.Fatalf("expected one claim winner and nineteen conflicts, got %d winners", wins)
		}
	}) {
		return
	}
	awarded := assignmentFacts{
		Status: "accepted", Version: 2, DispatchGeneration: 1,
		AssignmentID: assignmentID, ResponderID: winner.id, Assignments: 1,
		Events: 2, Jobs: 2, ClaimEvents: 1, ClaimJobs: 1, ClaimKeys: 1,
	}
	f.assertAssignmentFacts(t, published.ID, awarded)

	t.Run("a reader of the awarded case does not serialize competing claims", func(t *testing.T) {
		tx, err := f.db.Begin(f.ctx)
		if err != nil {
			t.Fatal("could not start a concurrent case reader")
		}
		defer tx.Rollback(f.ctx)
		if _, err := tx.Exec(f.ctx, "SELECT id FROM public.cases WHERE id = $1 FOR SHARE", published.ID); err != nil {
			t.Fatal("could not lock the assigned case for reading")
		}
		loser := actors[0]
		if loser.id == winner.id {
			loser = actors[1]
		}
		assertAssignmentError(t, claim(loser.access, newID(t), initial.Version), http.StatusConflict, "CASE_ALREADY_ASSIGNED")
		assertAssignmentError(t, claim(unverifiedAccess, newID(t), initial.Version), http.StatusForbidden, "ACCESS_DENIED")
		f.assertAssignmentFacts(t, published.ID, awarded)
	})

	t.Run("reads the current participant grant and keeps it while paused", func(t *testing.T) {
		assertSafeAssignmentResponse(t, f.api(http.MethodGet, path, nil, unverifiedAccess, ""), published, "accepted")
		for _, availability := range []string{"available", "paused"} {
			if availability == "paused" {
				f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": availability}, winner.access, newID(t)).want(t, http.StatusOK)
			}
			for _, actor := range []responderActor{owner, winner} {
				if assertPrivateAssignmentResponse(t, f.api(http.MethodGet, path, nil, actor.access, ""),
					published, winner.id, awarded.Version) != assignmentID {
					t.Fatal("case detail returned the wrong assignment")
				}
			}
			f.assertAssignmentLists(t, winner, published, awarded)
			if assertPrivateAssignmentResponse(t, claim(winner.access, claimKey, initial.Version),
				published, winner.id, awarded.Version) != assignmentID {
				t.Fatal("claim replay returned a different assignment")
			}
			f.assertAssignmentFacts(t, published.ID, awarded)
		}
	})

	t.Run("failed claim and retry preserve an unrelated physical case", func(t *testing.T) {
		f.testClaimPhysicalIsolation(t)
	})

	t.Run("release revokes private access and records a new dispatch generation", func(t *testing.T) {
		f.testAssignmentRelease(t, published, owner, winner, claimKey, initial, awarded)
	})
}

func (f caseTestFixture) testClaimPhysicalIsolation(t *testing.T) {
	t.Helper()
	reporter, access := f.reporter(t)
	body := f.publication(t)
	target := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
	controlBody := f.publication(t)
	control := f.assertPublished(t, f.createCase(controlBody, access, newID(t)), reporter, controlBody)
	actor := f.newAssignmentResponder(t, body.Location)
	snapshot := func(caseID string) string {
		return (caseMessageFixture{caseTestFixture: f}).erasurePushSnapshot(t, `SELECT jsonb_build_array(
			(SELECT jsonb_build_array(to_jsonb(c),c.xmin::text) FROM public.cases c WHERE id=$1),
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(e),e.xmin::text) ORDER BY id) FROM public.case_events e WHERE case_id=$1),
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(j),j.xmin::text) ORDER BY j.id) FROM public.outbox_jobs j
				JOIN public.case_events e ON e.id=j.event_id WHERE e.case_id=$1),
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(a),a.xmin::text) ORDER BY id) FROM public.case_assignments a WHERE case_id=$1),
			(SELECT jsonb_agg(jsonb_build_array(to_jsonb(i),i.xmin::text) ORDER BY operation) FROM public.idempotency_records i
				WHERE case_id=$1))::text`, caseID)
	}
	beforeTarget, beforeControl := snapshot(target.ID), snapshot(control.ID)
	key := newID(t)
	attempt := func() response { return f.assignmentCommand("/cases/"+target.ID+"/claim", nil, actor.access, key, 1) }
	t.Run("fault restores original target and control tuples", func(t *testing.T) {
		f.failAssignmentOutbox(t, "assigned")
		wantError(t, attempt(), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		if snapshot(target.ID) != beforeTarget || snapshot(control.ID) != beforeControl {
			t.Fatal("failed claim rewrote target or unrelated case, event, outbox, assignment or receipt tuples")
		}
	})
	assigned := assertPrivateAssignmentResponse(t, attempt(), target, actor.id, 2)
	if replayed := assertPrivateAssignmentResponse(t, attempt(), target, actor.id, 2); replayed != assigned {
		t.Fatal("successful retry and replay returned different assignments")
	}
	f.assertAssignmentFacts(t, target.ID, assignmentFacts{
		Status: "accepted", Version: 2, DispatchGeneration: 1, AssignmentID: assigned, ResponderID: actor.id,
		Assignments: 1, Events: 2, Jobs: 2, ClaimEvents: 1, ClaimJobs: 1, ClaimKeys: 1,
	})
	if snapshot(control.ID) != beforeControl {
		t.Fatal("successful retry rewrote an unrelated case or any of its transaction rows")
	}
	t.Log("failed claim restored original tuples; same-key retry committed once without touching the control")
}

func (f caseTestFixture) testConcurrentAssignmentSuspension(
	t *testing.T, caseID string, candidate responderActor, initial assignmentFacts,
) {
	t.Helper()
	f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "available"}, candidate.access, newID(t)).want(t, http.StatusOK)
	tx, err := f.db.Begin(f.ctx)
	if err != nil {
		t.Fatal("could not begin the concurrent eligibility change")
	}
	defer tx.Rollback(f.ctx)
	if _, err := tx.Exec(f.ctx, "UPDATE public.responder_profiles SET verification_status = 'suspended' WHERE user_id = $1", candidate.id); err != nil {
		t.Fatal("could not prepare a responder suspension")
	}
	key := newID(t)
	replied := make(chan response, 1)
	go func() {
		replied <- f.assignmentCommand("/cases/"+caseID+"/claim", nil, candidate.access, key, initial.Version)
	}()
	wait, cancel := context.WithTimeout(f.ctx, time.Second)
	defer cancel()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var blocked bool
		if err := f.db.QueryRow(wait, `
			SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1::integer = ANY(pg_blocking_pids(pid)))
		`, int32(tx.Conn().PgConn().PID())).Scan(&blocked); err != nil {
			t.Fatal("could not observe concurrent claim lock contention")
		}
		if blocked {
			break
		}
		select {
		case <-poll.C:
		case <-wait.Done():
			t.Fatal("claim did not wait for the eligibility decision")
		case <-replied:
			t.Fatal("claim completed before the eligibility decision committed")
		}
	}
	if err := tx.Commit(f.ctx); err != nil {
		t.Fatal("could not commit the concurrent suspension")
	}
	assertAssignmentError(t, <-replied, http.StatusForbidden, "ACCESS_DENIED")
	f.assertAssignmentFacts(t, caseID, initial)
}

func (f caseTestFixture) testAssignmentRelease(
	t *testing.T, published publishedCase, owner, winner responderActor, claimKey string, initial, awarded assignmentFacts,
) {
	path := "/cases/" + published.ID
	history := path + "/events?limit=1"
	first := f.api(http.MethodGet, history, nil, winner.access, "")
	assertCaseNoStore(t, first)
	page := decode[casePage[caseObject]](t, first, http.StatusOK)
	if page.View != "private" || len(page.Items) != 1 || page.Next == nil {
		t.Fatal("an active assignment did not receive a private history cursor")
	}
	assertEvent(t, page.Items[0], "created", true)
	next := history + "&cursor=" + url.QueryEscape(*page.Next)
	tail := decode[casePage[caseObject]](t, f.api(http.MethodGet, next, nil, winner.access, ""), http.StatusOK)
	if tail.View != "private" || len(tail.Items) != 1 || tail.Next != nil {
		t.Fatal("the private history cursor did not paginate the assignment event")
	}
	assertEvent(t, tail.Items[0], "assigned", true)

	const reason = "DEMO responder unavailable to continue"
	releaseKey := newID(t)
	release := func(value, access, key string, version int) response {
		return f.assignmentCommand(path+"/release", map[string]string{"reason": value}, access, key, version)
	}
	claim := func(key string, version int) response {
		return f.assignmentCommand(path+"/claim", nil, winner.access, key, version)
	}
	wantError(t, release(reason, owner.access, newID(t), awarded.Version), http.StatusForbidden, "ACCESS_DENIED")
	wantError(t, release(reason, winner.access, releaseKey, initial.Version), http.StatusConflict, "VERSION_CONFLICT")
	wantError(t, release("  ", winner.access, releaseKey, awarded.Version), http.StatusBadRequest, "VALIDATION_FAILED")
	f.assertAssignmentFacts(t, published.ID, awarded)
	t.Run("release rolls back the assignment end and dispatch when the outbox insert fails", func(t *testing.T) {
		f.failAssignmentOutbox(t, "assignment_released")
		wantError(t, release(reason, winner.access, releaseKey, awarded.Version), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		f.assertAssignmentFacts(t, published.ID, awarded)
	})

	checkReleaseTask := func(want int) {
		t.Helper()
		var count int
		err := f.db.QueryRow(f.ctx, `SELECT count(*) FROM public.operator_tasks
            WHERE case_id=$1 AND region_id=$2 AND kind='voluntary_release' AND dispatch_generation=2
            AND resolved_at IS NULL`, published.ID, f.regionID).Scan(&count)
		if err != nil || count != want {
			t.Fatal("unexpected voluntary release notice count", count, err)
		}
	}
	t.Run("operator notification failure leaves the assignment and receipt intact", func(t *testing.T) {
		f.caseDDL(t, `ALTER TABLE public.operator_tasks ADD CONSTRAINT demo_block_release_notice
            CHECK (kind <> 'voluntary_release') NOT VALID`)
		t.Cleanup(func() { f.caseDDL(t, "ALTER TABLE public.operator_tasks DROP CONSTRAINT demo_block_release_notice") })
		wantError(t, release(reason, winner.access, releaseKey, awarded.Version), http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
		f.assertAssignmentFacts(t, published.ID, awarded)
		checkReleaseTask(0)
	})

	ended := assignmentFacts{
		Status: "open", Version: 3, DispatchGeneration: 2, Assignments: 1, EndReason: reason,
		Events: 3, Jobs: 4, ClaimEvents: 1, ClaimJobs: 1, ClaimKeys: 1, ReleaseEvents: 1, ReleaseJobs: 2, ReleaseKeys: 1,
	}
	assertSafeAssignmentResponse(t, release("  "+reason+"  ", winner.access, releaseKey, awarded.Version), published, "open")
	assertSafeAssignmentResponse(t, release(reason, winner.access, releaseKey, awarded.Version), published, "open")
	assertSafeAssignmentResponse(t, claim(claimKey, initial.Version), published, "open")
	assertSafeAssignmentResponse(t, f.api(http.MethodGet, path, nil, winner.access, ""), published, "open")
	wantError(t, release("DEMO different reason", winner.access, releaseKey, awarded.Version), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	wantError(t, f.api(http.MethodGet, next, nil, winner.access, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	checkReleaseTask(1)
	f.assertAssignmentLists(t, winner, published, ended)
	f.assertAssignmentFacts(t, published.ID, ended)

	f.exec(t, "UPDATE public.cases SET visibility = 'restricted' WHERE id = $1", published.ID)
	assertAssignmentError(t, claim(claimKey, initial.Version), http.StatusNotFound, "NOT_FOUND")
	assertFollowUpNoContent(t, release(reason, winner.access, releaseKey, awarded.Version))
	f.assertAssignmentFacts(t, published.ID, ended)
	f.exec(t, "UPDATE public.cases SET visibility = 'listed' WHERE id = $1", published.ID)

	f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "available"}, winner.access, newID(t)).want(t, http.StatusOK)
	secondKey := newID(t)
	wantError(t, claim(secondKey, awarded.Version), http.StatusConflict, "VERSION_CONFLICT")
	f.assertAssignmentFacts(t, published.ID, ended)
	secondID := assertPrivateAssignmentResponse(t, claim(secondKey, ended.Version), published, winner.id, ended.Version+1)
	if secondID == awarded.AssignmentID {
		t.Fatal("a new claim reused an ended assignment")
	}
	wantError(t, f.api(http.MethodGet, next, nil, winner.access, ""), http.StatusBadRequest, "VALIDATION_FAILED")
	assertSafeAssignmentResponse(t, claim(claimKey, initial.Version), published, "accepted")
	assertSafeAssignmentResponse(t, release(reason, winner.access, releaseKey, awarded.Version), published, "accepted")
	reassigned := ended
	reassigned.Status, reassigned.AssignmentID, reassigned.ResponderID = "accepted", secondID, winner.id
	reassigned.Version++
	reassigned.Assignments++
	reassigned.Events++
	reassigned.Jobs++
	reassigned.ClaimEvents++
	reassigned.ClaimJobs++
	reassigned.ClaimKeys++
	f.assertAssignmentFacts(t, published.ID, reassigned)
	checkReleaseTask(1)
}

func (f caseTestFixture) newAssignmentResponder(t *testing.T, point publicationLocation) responderActor {
	t.Helper()
	id, access := f.reporter(t)
	f.seedApprovedAssignmentResponder(t, id, point)
	return responderActor{id: id, access: access}
}

func (f caseTestFixture) seedApprovedAssignmentResponder(t *testing.T, account string, point publicationLocation) {
	t.Helper()
	f.exec(t, `
		INSERT INTO public.responder_profiles
		    (user_id, region_id, verification_status, display_name, verification_contact_type, verification_contact_value,
		     area_center, radius_m, animal_types, requested_capabilities, approved_capabilities, availability, created_at, updated_at)
		VALUES ($1, $2, 'approved', 'DEMO Assignment Responder', 'email', $3,
		        ST_SetSRID(ST_MakePoint($4, $5), 4326)::geography, 5000, ARRAY['dog'],
		        ARRAY['basic_assistance'], ARRAY['basic_assistance'], 'available', now(), now())
	`, account, f.regionID, responderTestContact, point.Lon, point.Lat)
}

func (f caseTestFixture) assignmentCommand(path string, body any, access, key string, version int) response {
	headers := http.Header{}
	if access != "" {
		headers.Set("Authorization", "Bearer "+access)
	}
	headers.Set("Idempotency-Key", key)
	headers.Set("If-Match", strconv.Quote(strconv.Itoa(version)))
	return f.request(http.MethodPost, apiURL+path, body, headers)
}

func assertAssignmentError(t *testing.T, reply response, status int, code string) {
	t.Helper()
	wantError(t, reply, status, code)
	envelope := decode[caseObject](t, reply, status)
	assertCaseFields(t, envelope, "error")
	var detail caseObject
	if err := json.Unmarshal(envelope["error"], &detail); err != nil {
		t.Fatal("expected a case error object")
	}
	assertCaseFields(t, detail, "code", "message_key", "request_id", "field_errors", "retry_after_seconds")
	if caseString(detail, "message_key") == "" || string(detail["field_errors"]) != "[]" || string(detail["retry_after_seconds"]) != "null" {
		t.Fatal("unexpected advisory fields in case error")
	}
}

func assertPrivateAssignmentResponse(t *testing.T, reply response, original publishedCase, responderID string, version int) string {
	t.Helper()
	assertCaseNoStore(t, reply)
	return assertPrivateAssignment(t, decode[publishedCase](t, reply, http.StatusOK), original, responderID, version)
}

func assertPrivateAssignment(t *testing.T, item, original publishedCase, responderID string, version int) string {
	t.Helper()
	if item.ID != original.ID || item.ReporterID != original.ReporterID || item.Status != "accepted" || item.Version != version ||
		!reflect.DeepEqual(item.Location, original.Location) || !reflect.DeepEqual(item.Landmark, original.Landmark) ||
		!reflect.DeepEqual(item.Description, original.Description) || item.ReporterPhone != nil || item.Assignment == nil {
		t.Fatal("participant projection did not contain the current assignment and exact case details")
	}
	var assignment struct {
		ID          string    `json:"id"`
		ResponderID string    `json:"responder_id"`
		StartedAt   time.Time `json:"started_at"`
	}
	if err := json.Unmarshal(*item.Assignment, &assignment); err != nil ||
		assignment.ID == "" || assignment.ResponderID != responderID || assignment.StartedAt.IsZero() {
		t.Fatal("participant projection returned invalid assignment metadata")
	}
	return assignment.ID
}

func assertSafeAssignmentResponse(t *testing.T, reply response, original publishedCase, status string) {
	t.Helper()
	assertCaseNoStore(t, reply)
	item := decode[caseObject](t, reply, http.StatusOK)
	if status == "open" {
		assertPublicCase(t, item, original.ID, original.PublicPoint)
		return
	}
	assertCaseFields(t, item, "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district")
	if caseString(item, "id") != original.ID || caseString(item, "status") != status {
		t.Fatal("safe case projection did not report the current case and status")
	}
	var point *geo.Point
	if json.Unmarshal(item["approximate_point"], &point) != nil || !reflect.DeepEqual(point, original.PublicPoint) {
		t.Fatal("safe case projection did not use the stored approximate point")
	}
	if point != nil {
		var position caseObject
		if json.Unmarshal(item["approximate_point"], &position) != nil {
			t.Fatal("expected an approximate point object")
		}
		assertCaseFields(t, position, "lat", "lon")
	}
}

func (f caseTestFixture) assertAssignmentLists(t *testing.T, actor responderActor, original publishedCase, expected assignmentFacts) {
	t.Helper()
	for _, query := range []struct{ path, scope string }{
		{"/me/cases?scope=accepted", "accepted"},
		{"/responder/cases?scope=active", "active"},
	} {
		reply := f.api(http.MethodGet, query.path, nil, actor.access, "")
		assertCaseNoStore(t, reply)
		page := decode[casePage[publishedCase]](t, reply, http.StatusOK)
		if page.Scope != query.scope || page.Next != nil || page.Items == nil {
			t.Fatal("assignment list returned an invalid page")
		}
		if expected.AssignmentID == "" {
			if len(page.Items) != 0 {
				t.Fatal("assignment list retained a released case")
			}
			continue
		}
		if len(page.Items) != 1 || assertPrivateAssignment(t, page.Items[0], original, actor.id, expected.Version) != expected.AssignmentID {
			t.Fatal("assignment list did not contain the current participant projection")
		}
	}
}

func (f caseTestFixture) failAssignmentOutbox(t *testing.T, eventType string) {
	t.Helper()
	f.caseDDL(t, `
		CREATE FUNCTION public.demo_fail_assignment_outbox() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (SELECT 1 FROM public.case_events WHERE id = NEW.event_id AND type = TG_ARGV[0]) THEN
				RAISE EXCEPTION 'DEMO assignment outbox failure';
			END IF;
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_assignment_outbox()") })
	f.caseDDL(t, `
		CREATE TRIGGER demo_fail_assignment_outbox BEFORE INSERT ON public.outbox_jobs
		FOR EACH ROW EXECUTE FUNCTION public.demo_fail_assignment_outbox('`+eventType+`')`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_assignment_outbox ON public.outbox_jobs") })
}

type assignmentFacts struct {
	Status, AssignmentID, ResponderID, EndReason string
	Version, DispatchGeneration, Assignments     int
	Events, Jobs                                 int
	ClaimEvents, ClaimJobs, ClaimKeys            int
	ReleaseEvents, ReleaseJobs, ReleaseKeys      int
}

func (f caseTestFixture) assertAssignmentFacts(t *testing.T, caseID string, want assignmentFacts) {
	t.Helper()
	var got assignmentFacts
	err := f.db.QueryRow(f.ctx, `
		WITH events AS (SELECT * FROM public.case_events WHERE case_id = $1),
		     jobs AS (
		         SELECT j.*, e.type FROM public.outbox_jobs j JOIN events e ON e.id = j.event_id
		     ),
		     keys AS (SELECT * FROM public.idempotency_records WHERE case_id = $1),
		     assignments AS (SELECT * FROM public.case_assignments WHERE case_id = $1)
		SELECT c.status, c.version, c.dispatch_generation,
		       (SELECT count(*) FROM assignments),
		       coalesce((SELECT id::text FROM assignments WHERE ended_at IS NULL), ''),
		       coalesce((SELECT responder_id::text FROM assignments WHERE ended_at IS NULL), ''),
		       coalesce((SELECT end_reason FROM assignments WHERE ended_at IS NOT NULL ORDER BY ended_at DESC LIMIT 1), ''),
		       (SELECT count(*) FROM events), (SELECT count(*) FROM jobs),
		       (SELECT count(*) FROM events WHERE type = 'assigned' AND safe_payload = '{}'::jsonb),
		       (SELECT count(*) FROM jobs WHERE type = 'assigned' AND kind = 'case_assigned'),
		       (SELECT count(*) FROM keys WHERE operation = 'case.claim' AND assignment_id IS NOT NULL),
		       (SELECT count(*) FROM events WHERE type = 'assignment_released' AND safe_payload = '{}'::jsonb),
		       (SELECT count(DISTINCT kind) FROM jobs WHERE type = 'assignment_released'
		          AND kind IN ('case_assignment_released', 'evaluate_case_dispatch')),
		       (SELECT count(*) FROM keys WHERE operation = 'case.release' AND assignment_id IS NOT NULL)
		FROM public.cases c WHERE c.id = $1
	`, caseID).Scan(&got.Status, &got.Version, &got.DispatchGeneration, &got.Assignments, &got.AssignmentID, &got.ResponderID,
		&got.EndReason, &got.Events, &got.Jobs, &got.ClaimEvents, &got.ClaimJobs, &got.ClaimKeys,
		&got.ReleaseEvents, &got.ReleaseJobs, &got.ReleaseKeys)
	if err != nil {
		t.Fatal("could not read isolated assignment state")
	}
	if got != want {
		t.Fatalf("unexpected assignment state: got %+v, want %+v", got, want)
	}
}
