package integration

import (
	"os"
	"testing"
)

func (f caseTestFixture) assertReviewHandoff(t *testing.T, reviewID, state string) {
	t.Helper()
	var ok bool
	err := f.db.QueryRow(f.ctx, `
		SELECT count(*) = 1 AND bool_and(
		    r.state = $2 AND e.visibility_class = 'staff' AND j.kind = 'case_' || r.type
		    AND j.dedup_key = j.kind || ':' || e.id::text AND j.available_at = r.created_at
		    AND j.status = 'done' AND j.attempts = 0 AND j.last_error_code IS NULL)
		FROM public.case_review_requests r
		JOIN public.case_events e ON e.case_id = r.case_id AND e.type = r.type
		    AND e.actor_id = r.reporter_id AND e.created_at = r.created_at
		JOIN public.outbox_jobs j ON j.event_id = e.id
		WHERE r.id = $1`, reviewID, state).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("expected one %s review with a staff event and a completed handoff", state)
	}
}

// Use the actual API-created pair: resolved cancellation and queued reopening.
// All simulations of old data are local to this transaction.
func (f caseTestFixture) testReviewMigration(t *testing.T, caseID, reopenID string) {
	script, err := os.ReadFile("../../db/migrations/0026_case_review_handoff.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := f.db.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(f.ctx)
	tag, err := tx.Exec(f.ctx, `
		UPDATE public.outbox_jobs j SET status = 'failed', attempts = 5, last_error_code = 'DELIVERY_FAILED'
		FROM public.case_events e WHERE e.id = j.event_id AND e.case_id = $1
		    AND j.kind = 'case_cancelled' AND j.status = 'pending'`, caseID)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("expected a separate deliverable cancellation notice")
	}
	tag, err = tx.Exec(f.ctx, `
		CREATE TEMP TABLE demo_handoffs ON COMMIT DROP AS
		SELECT j.id, j.event_id, to_jsonb(j) AS job, e.ctid AS event_row, r.id AS review_id, r.ctid AS review_row
		FROM public.outbox_jobs j JOIN public.case_events e ON e.id = j.event_id
		LEFT JOIN public.case_review_requests r ON r.case_id = e.case_id AND r.type = e.type
		    AND r.reporter_id = e.actor_id AND r.created_at = e.created_at
		WHERE e.case_id = $1`, caseID)
	if err != nil || tag.RowsAffected() < 3 {
		t.Fatal("could not snapshot the lifecycle jobs and review records")
	}
	tag, err = tx.Exec(f.ctx, `UPDATE public.outbox_jobs SET status = 'pending'
		WHERE id IN (SELECT id FROM demo_handoffs WHERE review_id IS NOT NULL)`)
	if err != nil || tag.RowsAffected() != 2 {
		t.Fatal("could not reproduce the two legacy pending records")
	}
	for _, want := range []int64{2, 0} {
		tag, err = tx.Exec(f.ctx, string(script))
		if err != nil || tag.RowsAffected() != want {
			t.Fatalf("expected migration to reconcile %d review jobs: %v", want, err)
		}
	}
	var intact bool
	err = tx.QueryRow(f.ctx, `
		SELECT count(*) = (SELECT count(*) FROM demo_handoffs)
		    AND bool_and(to_jsonb(j) = s.job AND e.ctid = s.event_row
		        AND r.ctid IS NOT DISTINCT FROM s.review_row)
		FROM demo_handoffs s JOIN public.outbox_jobs j ON j.id = s.id
		JOIN public.case_events e ON e.id = j.event_id
		LEFT JOIN public.case_review_requests r ON r.id = s.review_id`).Scan(&intact)
	if err != nil || !intact {
		t.Fatal("migration changed review or event rows, delivery work or handoff metadata")
	}

	for _, probe := range []struct{ name, change string }{
		{"attempted", "UPDATE public.outbox_jobs SET attempts = 1 WHERE event_id = $1"},
		{"failed", "UPDATE public.outbox_jobs SET status = 'failed' WHERE event_id = $1"},
		{"leased", `UPDATE public.outbox_jobs SET status = 'leased', lease_token = gen_random_uuid(),
			lease_until = statement_timestamp() + interval '1 minute' WHERE event_id = $1`},
		{"prior failure", "UPDATE public.outbox_jobs SET last_error_code = 'DELIVERY_FAILED' WHERE event_id = $1"},
		{"dispatch metadata", "UPDATE public.outbox_jobs SET dispatch_generation = 1 WHERE event_id = $1"},
		{"rescheduled", "UPDATE public.outbox_jobs SET available_at = available_at + interval '1 minute' WHERE event_id = $1"},
		{"noncanonical key", "UPDATE public.outbox_jobs SET dedup_key = 'DEMO-' || dedup_key WHERE event_id = $1"},
		{"different kind", `UPDATE public.outbox_jobs SET kind = 'case_cancel_requested',
			dedup_key = 'case_cancel_requested:' || event_id::text WHERE event_id = $1`},
		{"wrong audience", "UPDATE public.case_events SET visibility_class = 'participant' WHERE id = $1"},
		{"wrong actor", "UPDATE public.case_events SET actor_id = NULL WHERE id = $1"},
		{"missing review", `DELETE FROM public.case_review_requests
			WHERE id = (SELECT review_id FROM demo_handoffs WHERE event_id = $1)`},
		{"future version", `UPDATE public.case_review_requests SET case_version = case_version + 1
			WHERE id = (SELECT review_id FROM demo_handoffs WHERE event_id = $1)`},
		{"unmatched review clock", `UPDATE public.case_review_requests SET created_at = created_at - interval '1 second'
			WHERE id = (SELECT review_id FROM demo_handoffs WHERE event_id = $1)`},
		{"ambiguous review", `INSERT INTO public.case_review_requests (case_id, reporter_id, case_version, type, reason, created_at)
			SELECT case_id, actor_id, 1, type, 'DEMO ambiguous review', created_at FROM public.case_events WHERE id = $1`},
		{"ambiguous event", `INSERT INTO public.case_events (case_id, sequence, type, actor_id, visibility_class, created_at)
			SELECT case_id, sequence + 1, type, actor_id, visibility_class, created_at FROM public.case_events WHERE id = $1`},
		{"other job for event", `INSERT INTO public.outbox_jobs (event_id, kind, dedup_key, available_at)
			SELECT event_id, kind, 'DEMO-' || dedup_key, available_at FROM public.outbox_jobs WHERE event_id = $1`},
	} {
		t.Run(probe.name, func(t *testing.T) {
			trial, err := tx.Begin(f.ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer trial.Rollback(f.ctx)
			var eventID string
			err = trial.QueryRow(f.ctx, `UPDATE public.outbox_jobs SET status = 'pending'
				WHERE id = (SELECT id FROM demo_handoffs WHERE review_id = $1) RETURNING event_id::text`, reopenID).Scan(&eventID)
			if err != nil {
				t.Fatal(err)
			}
			if changed, err := trial.Exec(f.ctx, probe.change, eventID); err != nil || changed.RowsAffected() != 1 {
				t.Fatalf("could not prepare migration control: %v", err)
			}
			if changed, err := trial.Exec(f.ctx, string(script)); err != nil || changed.RowsAffected() != 0 {
				t.Fatalf("migration must leave uncertain or non-pending work alone: %v", err)
			}
		})
	}
}
