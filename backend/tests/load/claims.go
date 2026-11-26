package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
)

// Use the same detail URL across claim/release so a stale grant is visible.
func checkDetail(ctx context.Context, path, token string, view string) error {
	r, err := call(ctx, "GET", path, token, "", nil)
	if err != nil {
		return err
	}
	if err := r.expect(200); err != nil {
		return err
	}
	if !strings.Contains(r.cache, "no-store") {
		return errors.New("case detail missing no-store")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(r.body, &fields); err != nil {
		return err
	}
	var id string
	if json.Unmarshal(fields["id"], &id) != nil || path != "/cases/"+id {
		return errors.New("case detail returned the wrong case")
	}
	if view == "private" {
		var location struct{ Lat, Lon float64 }
		var landmark string
		if json.Unmarshal(fields["location"], &location) != nil || json.Unmarshal(fields["private_landmark"], &landmark) != nil ||
			location.Lat != -37.5123 || location.Lon != -144.4962 || landmark != "DEMO private landmark" {
			return errors.New("winner did not receive the current private projection")
		}
		return nil
	}
	allowed := []string{"id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district"}
	if view == "eligible" {
		allowed = append(allowed, "observations", "urgency", "version", "approximate_distance_m", "media_placeholders")
		if string(fields["media_placeholders"]) != "[]" {
			return errors.New("unexpected fixture media")
		}
	}
	if len(fields) != len(allowed) {
		return errors.New("public case fields differ from the safe projection")
	}
	for _, key := range allowed {
		if _, ok := fields[key]; !ok {
			return errors.New("missing required public field")
		}
	}
	var point map[string]float64
	if json.Unmarshal(fields["approximate_point"], &point) != nil || len(point) != 2 || point["lat"] != -37.51 || point["lon"] != -144.50 {
		return errors.New("public case did not return the independent public point")
	}
	return nil
}
func raceClaims(ctx context.Context, db *pgx.Conn, tokens []string) error {
	// Row 909 has a distinct public point and is outside the measured claim range.
	id := caseID(909)
	path := "/cases/" + id
	var eligible int
	err := db.QueryRow(ctx, `SELECT count(*) FROM responder_case_matches WHERE case_id=$1 AND available AND
        responder_id BETWEEN $2::uuid AND $3::uuid`, id, actorID(0), actorID(19)).Scan(&eligible)
	if err != nil {
		return err
	}
	if eligible != 20 {
		return errors.New("expected twenty eligible contenders")
	}
	if err := checkDetail(ctx, path, "", "public"); err != nil {
		return err
	}
	var group, ready sync.WaitGroup
	gate := make(chan struct{})
	type attempt struct {
		actor  int
		result reply
		err    error
	}
	attempts := make(chan attempt, 20)
	ready.Add(20)
	for i := range 20 {
		group.Go(func() {
			ready.Done()
			<-gate
			r, err := call(ctx, "POST", path+"/claim", tokens[i], `"1"`, nil)
			attempts <- attempt{i, r, err}
		})
	}
	ready.Wait()
	close(gate)
	group.Wait()
	close(attempts)
	winner, conflicts := -1, 0
	for a := range attempts {
		if a.err != nil {
			return a.err
		}
		if a.result.status == 200 && winner < 0 {
			winner = a.actor
			continue
		}
		var problem struct{ Error struct{ Code string } }
		if a.result.status != 409 || json.Unmarshal(a.result.body, &problem) != nil || problem.Error.Code != "CASE_ALREADY_ASSIGNED" {
			return fmt.Errorf("unexpected competing claim response: HTTP %d", a.result.status)
		}
		conflicts++
	}
	if winner < 0 || conflicts != 19 {
		return errors.New("claim race did not award one winner")
	}
	var rows, active, awards int
	err = db.QueryRow(ctx, `SELECT count(*),count(*) FILTER (WHERE ended_at IS NULL AND responder_id=$2),
        (SELECT count(*) FROM case_events WHERE case_id=$1 AND type='assigned')
        FROM case_assignments WHERE case_id=$1`, id, actorID(winner)).Scan(&rows, &active, &awards)
	if err != nil {
		return err
	}
	if rows != 1 || active != 1 || awards != 1 {
		return errors.New("stored assignment or event count mismatch")
	}
	if err := checkDetail(ctx, path, tokens[winner], "private"); err != nil {
		return err
	}
	if err := checkDetail(ctx, path, tokens[(winner+1)%20], "public"); err != nil {
		return err
	}
	r, err := call(ctx, "POST", path+"/release", tokens[winner], `"2"`, map[string]string{"reason": "DEMO completed pilot check"})
	if err != nil {
		return err
	}
	if err := r.expect(200); err != nil {
		return err
	}
	if err := checkDetail(ctx, path, tokens[winner], "eligible"); err != nil {
		return err
	}
	fmt.Println("eligible_claimants=20 winners=1 expected_conflicts=19 stored_active_awards=1 private_grant_after_release=false")
	return nil
}
