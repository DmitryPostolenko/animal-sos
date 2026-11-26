package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type sample struct {
	kind  string
	reply reply
	err   error
}

func operation(ctx context.Context, role, round int, token string) sample {
	path := "/cases"
	method, kind, version, expected := "GET", "read", "", 200
	var body any
	switch {
	case role < 10 && role%2 == 0:
		method, kind, body, expected = "POST", "create", publication(), 201
	case role < 10:
		method, kind, version = "POST", "claim", `"1"`
		path += "/" + caseID(round*5+role/2+1) + "/claim"
	default:
		switch (role + round) % 4 {
		case 0:
			kind = "recent_list"
			path += "?region_id=" + region + "&limit=20"
			token = ""
		case 1:
			kind = "public_detail"
			path += "/" + caseID(200+(round*40+role)%800)
			token = ""
		case 2:
			kind = "inbox"
			path = "/notifications?limit=20"
		case 3:
			kind = "viewport"
			path += "?region_id=" + region + "&bbox=-144.515,-37.515,-144.505,-37.505&limit=20"
			token = ""
		}
	}
	r, err := call(ctx, method, path, token, version, body)
	if err == nil {
		err = r.expect(expected)
	}
	return sample{kind, r, err}
}

// Each client stays on one foreground screen and retains its own chat cursor.
func foregroundRead(ctx context.Context, client, round int, token string, cursor *string) (sample, bool) {
	interval := 30
	kind := "recent_list"
	path := "/cases?region_id=" + region + "&limit=20"
	switch {
	case client < 20:
		interval = 5
		kind = "chat_poll"
		path = "/cases/" + caseID(1001+client) + "/messages?limit=20"
		if *cursor != "" {
			path += "&after_cursor=" + url.QueryEscape(*cursor)
		}
	case client < 40:
		interval = 15
		kind = "public_detail"
		path = "/cases/" + caseID(201+client)
		token = ""
	default:
		token = ""
	}
	if round%interval != client%interval {
		return sample{}, false
	}
	r, err := call(ctx, "GET", path, token, "", nil)
	if err == nil {
		err = r.expect(200)
	}
	if err == nil && client < 20 {
		var page struct {
			Items []json.RawMessage
			After string `json:"after_cursor"`
		}
		want := 0
		if *cursor == "" {
			want = 1
		}
		if json.Unmarshal(r.body, &page) != nil || len(page.Items) != want || page.After == "" {
			err = errors.New("chat polling returned unexpected cursor or item count")
		}
		*cursor = page.After
	}
	return sample{kind, r, err}, true
}

func workload(ctx context.Context, db *pgx.Conn, tokens []string, profile string) error {
	// Poll committed outbox transitions during the phase, in the database clock.
	// The first observation bounds the completion lag conservatively.
	observeCtx, cancel := context.WithCancel(ctx)
	observed := make(chan observation, 1)
	done := make(chan struct{})
	go func() { defer close(done); observed <- observeJobs(observeCtx, db) }()
	defer func() { cancel(); <-done }()

	start := time.Now().Add(200 * time.Millisecond)
	results := make(chan sample, clients*rounds)
	var workers sync.WaitGroup
	for i, token := range tokens {
		workers.Go(func() {
			var cursor string
			for round := range rounds {
				role := (i - 11*round + clients*rounds) % clients
				// One mutation due every 100 ms; eight reads due every 200 ms.
				offset := time.Duration(role%10) * 100 * time.Millisecond
				if role >= 10 {
					offset = time.Duration((role-10)%5) * 200 * time.Millisecond
				}
				second := start.Add(time.Duration(round) * time.Second)
				if role < 10 || profile == "stress" {
					time.Sleep(time.Until(second.Add(offset)))
					result := operation(ctx, role, round, token)
					results <- result
					if result.err != nil {
						return
					}
				}
				if profile == "foreground" {
					time.Sleep(time.Until(second.Add(950 * time.Millisecond)))
					if result, due := foregroundRead(ctx, i, round, token, &cursor); due {
						results <- result
						if result.err != nil {
							return
						}
					}
				}
			}
		})
	}
	workers.Wait()
	close(results)
	var completed, started [rounds + 6]int
	samples := map[string][]time.Duration{}
	for s := range results {
		if s.err != nil {
			return fmt.Errorf("%s: %w", s.kind, s.err)
		}
		samples[s.kind] = append(samples[s.kind], s.reply.latency)
		if s.kind == "create" || s.kind == "claim" {
			bucket := int(s.reply.ended.Sub(start) / time.Second)
			if bucket < 0 || bucket >= len(completed) {
				return errors.New("write completion outside the measured window")
			}
			completed[bucket]++
			issued := int(s.reply.ended.Add(-s.reply.latency).Sub(start) / time.Second)
			if issued < 0 || issued >= len(started) {
				return errors.New("write start outside the measured window")
			}
			started[issued]++
		} else {
			samples["read"] = append(samples["read"], s.reply.latency)
		}
	}
	for _, route := range []string{"chat_poll", "public_detail", "recent_list", "viewport", "inbox"} {
		if times := samples[route]; len(times) > 0 {
			fmt.Printf("%s samples=%d p95_ms=%.3f\n", route, len(times), float64(p95(times))/float64(time.Millisecond))
		}
	}
	peak, full, issuedPeak := 0, 0, 0
	for i, n := range completed {
		issuedPeak = max(issuedPeak, started[i])
		peak = max(peak, n)
		if n >= 10 {
			full++
		}
	}
	elapsed := time.Since(start)
	fmt.Printf("profile=%s clients=%d scheduled_seconds=%d HTTP_elapsed_seconds=%.3f peak_issued_writes_per_second=%d peak_completed_writes_per_second=%d bins_with_10_or_more=%d\n",
		profile, clients, rounds, elapsed.Seconds(), issuedPeak, peak, full)
	// Wait for an observation for every mutation; do not compute p95 over a partial drain.
	obs := <-observed
	if obs.err != nil {
		return obs.err
	}
	inApp, err := inboxLag(ctx, db)
	if err != nil {
		return err
	}
	var rateErr error
	if elapsed > time.Duration(rounds+1)*time.Second {
		rateErr = errors.New("scheduled workload exceeded its one-second completion allowance")
	}
	if peak < 10 {
		rateErr = errors.New("write completion peak below 10/s")
	}
	readCount := 40 * rounds
	if profile == "foreground" {
		readCount = 20*(rounds/5) + 20*(rounds/15) + 10*(rounds/30)
	}
	return errors.Join(rateErr, latencyGate("read", samples["read"], readCount, 700*time.Millisecond),
		latencyGate("create", samples["create"], 5*rounds, time.Second), latencyGate("claim", samples["claim"], 5*rounds, time.Second),
		latencyGate("outbox_observed_done", obs.delays, 10*rounds, 10*time.Second), latencyGate("last_inbox_insert", inApp, 10*rounds, 10*time.Second))
}

type observation struct {
	delays []time.Duration
	err    error
}

func observeJobs(ctx context.Context, db *pgx.Conn) observation {
	seen := []string{}
	var delays []time.Duration
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for len(seen) < rounds*10 {
		select {
		case <-ctx.Done():
			return observation{err: errors.New("internal outbox drain timed out")}
		case <-ticker.C:
		}
		rows, err := db.Query(ctx, `SELECT j.id::text,extract(epoch FROM statement_timestamp()-e.created_at)::float8
            FROM outbox_jobs j JOIN case_events e ON e.id=j.event_id
            WHERE j.kind IN ('evaluate_case_dispatch','case_assigned') AND j.status='done' AND NOT(j.id::text=ANY($1::text[]))`, seen)
		if err != nil {
			return observation{err: err}
		}
		for rows.Next() {
			var id string
			var seconds float64
			if err := rows.Scan(&id, &seconds); err != nil {
				rows.Close()
				return observation{err: err}
			}
			seen = append(seen, id)
			delays = append(delays, time.Duration(seconds*float64(time.Second)))
		}
		if err := rows.Err(); err != nil {
			return observation{err: err}
		}
	}
	return observation{delays: delays}
}
func inboxLag(ctx context.Context, db *pgx.Conn) ([]time.Duration, error) {
	rows, err := db.Query(ctx, `SELECT j.kind,count(n.id),extract(epoch FROM max(n.created_at)-e.created_at)::float8
        FROM outbox_jobs j JOIN case_events e ON e.id=j.event_id LEFT JOIN in_app_notifications n ON n.event_id=e.id
        WHERE j.kind IN ('evaluate_case_dispatch','case_assigned')
        GROUP BY j.id,e.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var delays []time.Duration
	notifications := 0
	for rows.Next() {
		var kind string
		var count int
		var seconds *float64
		if err := rows.Scan(&kind, &count, &seconds); err != nil {
			return nil, err
		}
		want := 1
		if kind == "evaluate_case_dispatch" {
			want = clients - 1
		}
		if count != want || seconds == nil || *seconds < 0 {
			return nil, fmt.Errorf("%s inbox fanout=%d want=%d", kind, count, want)
		}
		notifications += count
		delays = append(delays, time.Duration(*seconds*float64(time.Second)))
	}
	fmt.Printf("inbox_notifications=%d\n", notifications)
	return delays, rows.Err()
}
