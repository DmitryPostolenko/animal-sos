package integration

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func (f caseTestFixture) testObservationBusyRetry(t *testing.T) {
	reporter, ownerAccess := f.reporter(t)
	witness, access := f.reporter(t)
	body := f.publication(t)
	item := f.assertPublished(t, f.createCase(body, ownerAccess, newID(t)), reporter, body)
	command := witnessObservation{
		Observations: []string{"visible_injury"},
		PrivateNote:  "DEMO observation retry",
		ObservedAt:   time.Now().UTC().Truncate(time.Second),
	}
	key := newID(t)
	write := func() response {
		return f.api(http.MethodPost, "/cases/"+item.ID+"/observations", command, access, key)
	}

	// Pause only the receipt insert. The duplicate still uses the normal
	// lock timeout while the first request holds its uncommitted write set.
	f.caseDDL(t, `CREATE FUNCTION public.demo_hold_observation_receipt() RETURNS trigger
		LANGUAGE plpgsql SET lock_timeout = '6s' AS $$
		BEGIN
			PERFORM pg_advisory_xact_lock(8615001);
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_hold_observation_receipt()") })
	f.caseDDL(t, `CREATE TRIGGER demo_hold_observation_receipt BEFORE INSERT ON public.idempotency_records
		FOR EACH ROW WHEN (NEW.observation_id IS NOT NULL)
		EXECUTE FUNCTION public.demo_hold_observation_receipt()`)
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_hold_observation_receipt ON public.idempotency_records") })

	gate, err := f.db.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback(f.ctx)
	if _, err := gate.Exec(f.ctx, "SELECT pg_advisory_xact_lock(8615001)"); err != nil {
		t.Fatal(err)
	}
	first := make(chan response, 1)
	go func() { first <- write() }()
	f.waitForObservationReceipt(t, int32(gate.Conn().PgConn().PID()), first)

	busy := write()
	wantError(t, busy, http.StatusConflict, "REQUEST_IN_PROGRESS")
	if busy.header.Get("Retry-After") != "2" {
		t.Fatal("busy observation did not advertise its retry delay")
	}
	f.assertFollowUpFacts(t, item.ID, witness, followUpFacts{})
	if err := gate.Commit(f.ctx); err != nil {
		t.Fatal(err)
	}
	// The client has no usable receipt until it retries the original key.
	(<-first).want(t, http.StatusCreated)
	time.Sleep(2 * time.Second)
	receipt := assertWitnessReceipt(t, write(), item.ID)
	f.assertStoredWitnessObservation(t, receipt, witness, command)
	f.assertFollowUpFacts(t, item.ID, witness, followUpFacts{
		Source: "observation", Observations: 1, PrivateEvents: 1, ObservationKeys: 1,
	})
}

func (f caseTestFixture) waitForObservationReceipt(t *testing.T, holder int32, first <-chan response) {
	t.Helper()
	ctx, cancel := context.WithTimeout(f.ctx, 5*time.Second)
	defer cancel()
	for {
		var blocked bool
		err := f.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE $1::integer=ANY(pg_blocking_pids(pid)) AND wait_event_type='Lock'
			AND wait_event='advisory')`, holder).Scan(&blocked)
		if err != nil {
			t.Fatal("could not observe the in-flight observation receipt")
		}
		if blocked {
			return
		}
		select {
		case result := <-first:
			t.Fatalf("first observation finished before receipt lock with HTTP %d", result.status)
		case <-time.After(10 * time.Millisecond):
		}
	}
}
