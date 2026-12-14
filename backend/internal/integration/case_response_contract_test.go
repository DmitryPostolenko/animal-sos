package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

type contractSample struct {
	Name         string          `json:"name"`
	Method       string          `json:"method"`
	Path         string          `json:"path"`
	Status       int             `json:"status"`
	ContentType  string          `json:"content_type"`
	CacheControl string          `json:"cache_control"`
	Body         json.RawMessage `json:"body"`
}

func TestCaseResponseContracts(t *testing.T) {
	if os.Getenv("ASOS_HTTP_CONTRACT") != "1" {
		t.Skip("requires the disposable case stack and OpenAPI validator")
	}
	f := newCaseTestFixture(t, true)
	var samples []contractSample
	capture := func(name, method, route string, r response) response {
		t.Helper()
		assertCaseNoStore(t, r)
		samples = append(samples, contractSample{
			Name: name, Method: method, Path: route, Status: r.status,
			ContentType: r.header.Get("Content-Type"), CacheControl: r.header.Get("Cache-Control"), Body: r.body,
		})
		return r
	}

	owner, access := f.reporter(t)
	body, key := f.publication(t), newID(t)
	publish := func(name, token string) response {
		const route = "/cases"
		return capture(name, http.MethodPost, route, f.api(http.MethodPost, route, body, token, key))
	}
	fresh := publish("publication", access)
	item := f.assertPublished(t, fresh, owner, body)
	replay := publish("replay", access)
	replay.want(t, http.StatusCreated)
	if !bytes.Equal(fresh.body, replay.body) {
		t.Fatal("replaying the same publication changed the response")
	}
	f.assertCaseCount(t, owner, 1)
	f.assertPublicationStored(t, item, owner, key, body)
	wantError(t, publish("denied", ""), http.StatusUnauthorized, "AUTH_REQUIRED")

	const detail = "/cases/{id}"
	path := strings.Replace(detail, "{id}", item.ID, 1)
	public := capture("public", http.MethodGet, detail, f.api(http.MethodGet, path, nil, "", ""))
	assertPublicCase(t, decode[caseObject](t, public, http.StatusOK), item.ID, item.PublicPoint)
	participant := capture("participant", http.MethodGet, detail, f.api(http.MethodGet, path, nil, access, ""))
	if !reflect.DeepEqual(decode[publishedCase](t, participant, http.StatusOK), item) {
		t.Fatal("reporter lost the published participant projection")
	}

	staff, session := f.moderationStaff(t)
	capture("staff_operations", http.MethodGet, "/admin/operations",
		staff.staff(http.MethodGet, "/operations?region_id="+f.regionID, nil, session, "")).want(t, http.StatusOK)
	readStaff := func(name, suffix string) response {
		return capture(name, http.MethodGet, "/admin"+detail+suffix, staff.staff(http.MethodGet, path+suffix, nil, session, ""))
	}
	initial := decode[caseObject](t, readStaff("staff_unassigned", ""), http.StatusOK)
	if caseString(initial, "id") != item.ID || string(initial["assignment"]) != "null" {
		t.Fatal("staff detail did not show the unassigned case")
	}

	_, witness := f.reporter(t)
	note := witnessObservation{Observations: []string{"visible_injury"}, ObservedAt: body.ObservedAt, PrivateNote: "DEMO private witness note"}
	assertWitnessReceipt(t, f.api(http.MethodPost, path+"/observations", note, witness, newID(t)), item.ID)
	responder := f.newAssignmentResponder(t, body.Location)
	claim := f.assignmentCommand(path+"/claim", nil, responder.access, newID(t), 1)
	assignment := assertPrivateAssignmentResponse(t, claim, item, responder.id, 2)
	if assertPrivateAssignmentResponse(t, readStaff("staff_assigned", ""), item, responder.id, 2) != assignment {
		t.Fatal("staff detail did not show the active assignment")
	}
	events := decode[regionalPage[caseObject]](t, readStaff("staff_events", "/events"), http.StatusOK)
	var observed witnessObservation
	if len(events.Items) != 3 || caseString(events.Items[0], "type") != "created" ||
		caseString(events.Items[1], "type") != "observations_added" || caseString(events.Items[2], "type") != "assigned" ||
		json.Unmarshal(events.Items[1]["observation"], &observed) != nil || !reflect.DeepEqual(observed, note) {
		t.Fatal("staff history did not preserve the ordered events and nested observation")
	}

	outcome := map[string]string{"outcome": "handed_over", "outcome_note": "DEMO transferred the animal to a clinic"}
	f.assignmentCommand(path+"/complete", outcome, responder.access, newID(t), 2).want(t, http.StatusOK)
	completed := decode[caseObject](t, readStaff("staff_completed", ""), http.StatusOK)
	if caseString(completed, "status") != "completed" || caseString(completed, "outcome") != outcome["outcome"] ||
		caseString(completed, "outcome_note") != outcome["outcome_note"] || string(completed["assignment"]) != "null" {
		t.Fatal("staff completion did not retain the outcome and close the assignment")
	}

	// Isolate the read policy at the deletion marker, before the cleanup worker runs.
	f.exec(t, `UPDATE public.cases SET deletion_requested_at=clock_timestamp(),visibility='hidden',moderation_state='hidden' WHERE id=$1`, item.ID)
	wantError(t, f.api(http.MethodGet, path, nil, access, ""), http.StatusNotFound, "NOT_FOUND")
	deleted := decode[caseObject](t, readStaff("staff_deleted", ""), http.StatusOK)
	for _, field := range []string{"reporter_id", "location", "location_updated_at", "description", "private_landmark", "outcome_note"} {
		if string(deleted[field]) != "null" {
			t.Fatalf("staff retained %s after the deletion marker", field)
		}
	}
	if caseString(deleted, "id") != item.ID || string(deleted["reporter_is_nearby"]) != "false" {
		t.Fatal("staff deletion projection lost case identity or revealed reporter proximity")
	}

	validateContractSamples(t, samples)
}

func validateContractSamples(t *testing.T, samples []contractSample) {
	t.Helper()
	payload, err := json.Marshal(samples)
	if err != nil {
		t.Fatal("could not encode HTTP contract samples")
	}
	cmd := exec.Command("python", "-B", "/contracts/live_responses.py")
	cmd.Stdin = bytes.NewReader(payload)
	output, err := cmd.Output()
	line := strings.TrimSpace(string(output))
	if err != nil {
		if regexp.MustCompile(`^OpenAPI live responses: [a-z_]+ failed \([a-zA-Z0-9_.-]+\)$`).MatchString(line) {
			t.Fatal(line)
		}
		t.Fatal("OpenAPI validator failed without a safe diagnostic")
	}
	if line != "OpenAPI live responses: 11 passed" {
		t.Fatal("OpenAPI validator did not confirm all sampled responses")
	}
	t.Log(line)
}
