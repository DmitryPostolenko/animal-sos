package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	mediaPG "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTrackMediaConcurrencyIntegration(t *testing.T) {
	if os.Getenv("ASOS_JOURNAL_RECOVERY") != "1" {
		t.Skip("requires a dedicated migrated synthetic PostgreSQL template")
	}
	config, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("invalid synthetic database configuration")
	}
	base := config.ConnConfig.Database
	config.ConnConfig.Database = "postgres"
	admin, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	for _, name := range []string{"worker_deletes", "worker_reschedules", "same_key_commit", "same_key_rollback"} {
		t.Run(name, func(t *testing.T) {
			_, db := cloneRecoveryDB(t, admin, base)
			f := trackFixture{t, db}
			switch name {
			case "worker_deletes", "worker_reschedules":
				f.trackWhileCleanupReleases(name == "worker_reschedules")
			default:
				f.trackWhileLinkUncommitted(name == "same_key_commit")
			}
		})
	}
}

func (f trackFixture) caseTrackJob(incident pgtype.UUID) pgtype.UUID {
	f.t.Helper()
	return f.id(`INSERT INTO public.deletion_jobs(id,case_id,requested_at,cleanup_due_at,available_at)
		VALUES(gen_random_uuid(),$1,now(),now()+interval '30 days',now()) RETURNING id`, incident)
}

func applyTrackMedia(ctx context.Context, tx pgx.Tx, job, incident pgtype.UUID) error {
	return postgres.Bind(tx, nil, nil, nil, nil, nil, nil, nil, nil, mediaPG.ErasureCleanupTracking()).TrackMedia(ctx, value.ID(job), value.ID{}, value.ID(incident))
}

func (f trackFixture) startConcurrentTrack(ctx context.Context, job, incident pgtype.UUID) (<-chan int32, <-chan error) {
	pid, done := make(chan int32, 1), make(chan error, 1)
	go func() {
		done <- pgx.BeginFunc(ctx, f.db, func(tx pgx.Tx) error {
			pid <- int32(tx.Conn().PgConn().PID())
			return applyTrackMedia(ctx, tx, job, incident)
		})
	}()
	return pid, done
}

func waitTrack[T any](t *testing.T, ctx context.Context, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-ctx.Done():
		t.Fatal("timed out waiting for TrackMedia concurrency fixture")
		var zero T
		return zero
	}
}

func (f trackFixture) blockedPID(ctx context.Context, holder, waiter int32, queryFragment string) int32 {
	f.t.Helper()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var actual int32
		if err := f.db.QueryRow(ctx, `SELECT coalesce((SELECT pid FROM pg_stat_activity
			WHERE ($2::integer=0 OR pid=$2) AND pid<>$1
			AND $1::integer=ANY(pg_blocking_pids(pid)) AND wait_event_type='Lock'
			AND strpos(query,$3)>0 LIMIT 1),0)`, holder, waiter, queryFragment).Scan(&actual); err != nil {
			f.t.Fatal(err)
		}
		if actual != 0 {
			return actual
		}
		select {
		case <-poll.C:
		case <-ctx.Done():
			f.t.Fatalf("no actual PostgreSQL lock witness for %s (%d blocked by %d)", queryFragment, waiter, holder)
		}
	}
}

func (f trackFixture) trackWhileCleanupReleases(reschedule bool) {
	f.t.Helper()
	t := f.t
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	owner, _, incident, _ := f.seed()
	const key = "accepted/demo-track-sweep"
	job := f.caseTrackJob(incident)
	f.cleanup(key, owner, incident, time.Now().UTC().Add(-time.Hour))
	f.exec(`UPDATE public.media_object_cleanup SET write_until=clock_timestamp()-interval '1 hour',
		sweep_until=CASE WHEN $2 THEN clock_timestamp()+interval '2 hours' END WHERE object_key=$1`, key, reschedule)
	// Block AFTER the real Release mutated the row, while its statement lock
	// is held. Claim already committed before the fake/local object deletion.
	f.exec(`CREATE FUNCTION public.demo_track_sweep_barrier() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF OLD.object_key='accepted/demo-track-sweep' THEN
			IF TG_OP='DELETE' THEN
				PERFORM pg_advisory_xact_lock(8611601);
			ELSIF OLD.cleanup_token IS NOT NULL AND NEW.cleanup_token IS NULL THEN
				PERFORM pg_advisory_xact_lock(8611601);
			END IF;
		END IF;
		RETURN NULL;
	END
	$$`)
	f.exec(`CREATE TRIGGER demo_track_sweep_barrier AFTER DELETE OR UPDATE ON public.media_object_cleanup
		FOR EACH ROW EXECUTE FUNCTION public.demo_track_sweep_barrier()`)
	gate, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback(t.Context())
	if _, err := gate.Exec(ctx, "SELECT pg_advisory_xact_lock(8611601)"); err != nil {
		t.Fatal(err)
	}
	objects, err := media.NewLocalStore(t.TempDir(), "https://localhost", [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	worker := mediaPG.NewWorker(f.db, objects, nil)
	worked := make(chan error, 1)
	go func() {
		did, err := worker.Cleanup.Next(ctx)
		if err == nil && !did {
			err = fmt.Errorf("worker did not acquire the synthetic cleanup key")
		}
		worked <- err
	}()
	workerPID := f.blockedPID(ctx, int32(gate.Conn().PgConn().PID()), 0, "WITH removed AS")
	f.assert("SELECT cleanup_token IS NOT NULL FROM public.media_object_cleanup WHERE object_key=$1", key)
	trackPID, tracked := f.startConcurrentTrack(ctx, job, incident)
	f.blockedPID(ctx, workerPID, waitTrack(t, ctx, trackPID), "WITH tracked AS")
	f.keys(job, nil)
	var releasedAt time.Time
	if err := f.db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&releasedAt); err != nil {
		t.Fatal(err)
	}
	if err := gate.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := waitTrack(t, ctx, worked); err != nil {
		t.Fatal(err)
	}
	if err := waitTrack(t, ctx, tracked); err != nil {
		t.Fatal(err)
	}
	f.keys(job, []string{key})
	if reschedule {
		f.assert(`SELECT cleanup_token IS NULL AND write_until<clock_timestamp() AND sweep_until>clock_timestamp()
			AND delete_after >= $2 AND delete_after<=clock_timestamp()
			FROM public.media_object_cleanup WHERE object_key=$1`, key, releasedAt)
		t.Log("real cleanup reschedule held the row; TrackMedia kept its returned link and expedited the updated row")
	} else {
		f.assert("SELECT NOT EXISTS(SELECT 1 FROM public.media_object_cleanup WHERE object_key=$1)", key)
		t.Log("real cleanup delete held the row; TrackMedia retained its snapshot-selected link without recreating the row")
	}
}

func (f trackFixture) trackWhileLinkUncommitted(commit bool) {
	f.t.Helper()
	t := f.t
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	owner, _, incident, _ := f.seed()
	const key = "accepted/demo-track-conflict"
	job := f.caseTrackJob(incident)
	f.cleanup(key, owner, incident, time.Now().UTC().Add(time.Hour))
	before := f.registry(key)
	first, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Rollback(t.Context())
	if err := applyTrackMedia(ctx, first, job, incident); err != nil {
		t.Fatal(err)
	}
	var firstWrite string
	if err := first.QueryRow(ctx, `SELECT jsonb_build_array(to_jsonb(o),xmin::text)::text
		FROM public.media_object_cleanup o WHERE object_key=$1`, key).Scan(&firstWrite); err != nil {
		t.Fatal(err)
	}
	secondPID, second := f.startConcurrentTrack(ctx, job, incident)
	f.blockedPID(ctx, int32(first.Conn().PgConn().PID()), waitTrack(t, ctx, secondPID), "WITH tracked AS")
	f.keys(job, nil)
	if f.registry(key) != before {
		t.Fatal("uncommitted tracker exposed a changed registry row")
	}
	var releasedAt time.Time
	if err := f.db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&releasedAt); err != nil {
		t.Fatal(err)
	}
	if commit {
		err = first.Commit(ctx)
	} else {
		err = first.Rollback(ctx)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := waitTrack(t, ctx, second); err != nil {
		t.Fatal(err)
	}
	f.keys(job, []string{key})
	if commit {
		if f.registry(key) != firstWrite {
			t.Fatal("ON CONFLICT linked row still expedited the first transaction's registry tuple")
		}
		t.Log("after the first tracker committed, the contender kept its ON CONFLICT result and left the first physical tuple intact")
	} else {
		f.assert("SELECT delete_after >= $2 AND delete_after <= clock_timestamp() FROM public.media_object_cleanup WHERE object_key=$1", key, releasedAt)
		if f.registry(key) == firstWrite {
			t.Fatal("rolled-back tracker left its tuple instead of the surviving tracker's version")
		}
		t.Log("after the first tracker rolled back, the contender inserted and expedited exactly one surviving key")
	}
}
