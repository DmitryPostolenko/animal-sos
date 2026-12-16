package integration

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// The reporter projection can change even before the physical observation
// does. Read the row itself, including its version to detect redundant upserts.
func (f caseTestFixture) assertResponseObservation(t *testing.T, caseID string, generation int32, state string, due *time.Time) string {
	t.Helper()
	var actualGeneration int32
	var actualState, version string
	var actualDue pgtype.Timestamptz
	if err := f.db.QueryRow(f.ctx, `SELECT dispatch_generation, response_state, due_at, xmin::text
		FROM public.case_response_observations WHERE case_id = $1`, caseID).
		Scan(&actualGeneration, &actualState, &actualDue, &version); err != nil || actualGeneration != generation ||
		actualState != state || actualDue.Valid != (due != nil) || (due != nil && !actualDue.Time.Equal(*due)) {
		t.Fatalf("unexpected physical observation: generation=%d state=%q due=%v err=%v", actualGeneration, actualState, actualDue, err)
	}
	return version
}

func testResponseObservationRollback(t *testing.T) {
	f := newResponseScheduleFixture(t)
	f.processNotice(t, f.lease)
	child := f.assertAfterSchedule(t, f.due)
	f.api(http.MethodPatch, responderProfilePath, map[string]string{"availability": "paused"},
		f.candidate.access, newID(t)).want(t, http.StatusOK)
	waitingVersion := f.assertResponseObservation(t, f.item.ID, 1, "waiting_for_acceptance", &f.due)
	// Make only the scheduled job ready; the original observation deadline remains unchanged.
	lease := f.claimNotice(t, child)
	before := f.snapshotJob(t, child)
	type signals struct{ tasks, events, inbox int }
	readSignals := func(t *testing.T) signals {
		t.Helper()
		var got signals
		if err := f.db.QueryRow(f.ctx, `SELECT
				(SELECT count(*) FROM public.operator_tasks WHERE case_id = $1),
				(SELECT count(*) FROM public.case_events WHERE case_id = $1),
				(SELECT count(*) FROM public.in_app_notifications WHERE case_id = $1 AND recipient_id = $2)`,
			f.item.ID, f.reporter.id).Scan(&got.tasks, &got.events, &got.inbox); err != nil {
			t.Fatalf("could not inspect the reporter signal's effects: %v", err)
		}
		return got
	}
	initialSignals := readSignals(t)
	if initialSignals.tasks != 0 || initialSignals.inbox != 0 || initialSignals.events == 0 {
		t.Fatal("fixture was not waiting without a reporter signal")
	}
	t.Run("fail only after the exact observation update", func(t *testing.T) {
		f.caseDDL(t, `CREATE FUNCTION public.demo_fail_response_observation_signal() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF NOT EXISTS (
					SELECT 1 FROM public.case_response_observations o
					JOIN public.case_events e ON e.case_id = o.case_id AND e.id = TG_ARGV[0]::uuid
					WHERE o.case_id = NEW.case_id AND o.dispatch_generation = NEW.dispatch_generation
						AND o.response_state = 'no_candidates'
						AND o.due_at = e.created_at + interval '15 minutes' AND NEW.due_at = o.due_at
				) THEN
					RAISE EXCEPTION 'DEMO operator signal fixture did not see the updated observation';
				END IF;
				RAISE EXCEPTION 'DEMO operator signal failed after the original deadline observation';
			END;
			$$`)
		t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_fail_response_observation_signal()") })
		// These IDs come from the synthetic case and its real dispatch event.
		f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_fail_response_observation_signal BEFORE INSERT ON public.operator_tasks
			FOR EACH ROW WHEN (NEW.case_id = '%s'::uuid AND NEW.kind = 'no_candidates')
			EXECUTE FUNCTION public.demo_fail_response_observation_signal('%s')`, f.item.ID, f.lease.EventID.String()))
		t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_fail_response_observation_signal ON public.operator_tasks") })

		err := notifications.Outbox(f.db, cases.WorkerOutboxLeases(f.db), cases.WorkerOutboxDelivery, moderation.ProjectionDeliveredMarker()).Deliver(f.ctx, lease)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Message != "DEMO operator signal failed after the original deadline observation" {
			t.Fatalf("expected the witnessed late signal failure: %v", err)
		}
		if f.assertResponseObservation(t, f.item.ID, 1, "waiting_for_acceptance", &f.due) != waitingVersion ||
			f.snapshotJob(t, child) != before || readSignals(t) != initialSignals {
			t.Fatal("late signal failure committed the observation, changed the lease or left signal effects")
		}
		assertInbox(t, f.inbox(f.reporter.access, ""))
	})

	f.processNotice(t, lease)
	f.assertNoticeJob(t, child, "done", 1, 1)
	version := f.assertResponseObservation(t, f.item.ID, 1, "no_candidates", &f.due)
	f.assertOperatorSignal(t, f.item.ID, f.reporter, "no_candidates")
	want := signals{tasks: initialSignals.tasks + 1, events: initialSignals.events + 1, inbox: initialSignals.inbox + 1}
	if readSignals(t) != want {
		t.Fatal("retry did not commit exactly one task, event and reporter inbox item")
	}
	f.processNotice(t, lease)
	if f.assertResponseObservation(t, f.item.ID, 1, "no_candidates", &f.due) != version || readSignals(t) != want {
		t.Fatal("spent lease rewrote the observation or duplicated its signal")
	}
}
