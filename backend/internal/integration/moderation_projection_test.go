package integration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestModerationProjectionIntegration(t *testing.T) {
	if os.Getenv("ASOS_MODERATION_PROJECTION") != "1" {
		t.Skip("requires fresh disposable PostGIS, with delivery and push workers off")
	}
	db := openModerationProjectionFixture(t)
	f := caseTestFixture{fixture: fixture{ctx: t.Context(), db: db}, regionID: newID(t)}
	assertCleanupDB(t, f, "projection requires a fresh disposable database", `SELECT NOT EXISTS(SELECT 1 FROM public.moderation_notices)
		AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications)`)
	f.exec(t, `INSERT INTO public.service_regions(id,name,polygon,timezone,locale)
		VALUES($1,'DEMO moderation projection',ST_MakeEnvelope(0,0,1,1,4326),'Etc/UTC','en')`, f.regionID)
	t.Run("exact projection conflict and recipient condition", f.testModerationProjectionFields)
	t.Run("deferred failure rolls back both physical writes", f.testModerationProjectionRollback)
	t.Run("competing polls skip the first locked batch", f.testModerationProjectionBatch)
	t.Run("recipient status is read on the statement snapshot", f.testModerationProjectionRecipientSnapshot)
}

// Clone the migrated template before the app or other synthetic suites write
// into it. The original Compose database remains available for Cleanup.
func openModerationProjectionFixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("invalid synthetic database configuration")
	}
	template := pgx.Identifier{cfg.ConnConfig.Database}.Sanitize()
	cfg.ConnConfig.Database = "postgres"
	admin, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	name := "demo_projection_" + newID(t)
	dbName := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+dbName+" TEMPLATE "+template); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+dbName); err != nil {
			t.Error(err)
		}
	})
	dbCfg := admin.Config()
	dbCfg.ConnConfig.Database = name
	db, err := pgxpool.NewWithConfig(t.Context(), dbCfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

func (f caseTestFixture) moderationAccount(t *testing.T, status string) string {
	t.Helper()
	id := newID(t)
	f.exec(t, "INSERT INTO public.identity_accounts(id,email,locale,status) VALUES($1,$2,'en',$3)", id, demoEmail(t), status)
	return id
}

func (f caseTestFixture) moderationIntent(t *testing.T, recipient, key string, report any) string {
	t.Helper()
	id := newID(t)
	f.exec(t, `INSERT INTO public.moderation_notices(id,recipient_id,report_id,message_key,created_at)
		VALUES($1,$2,$3,$4,clock_timestamp()-interval '1 hour')`, id, recipient, report, key)
	return id
}

func (f caseTestFixture) projectModeration(t *testing.T, want int) {
	t.Helper()
	count, err := notifications.Outbox(f.db, nil, nil, moderation.ProjectionDeliveredMarker()).Moderation(f.ctx)
	if err != nil || count != want {
		t.Fatalf("expected %d advanced notices, got %d: %v", want, count, err)
	}
}

func (f caseTestFixture) testModerationProjectionFields(t *testing.T) {
	active, inactive := f.moderationAccount(t, "active"), f.moderationAccount(t, "suspended")
	report := newID(t)
	f.exec(t, `INSERT INTO public.reports(id,reporter_id,region_id,target_type,target_id,category)
		VALUES($1,$2,$3,'user',$4,'other')`, report, active, f.regionID, inactive)
	warning := f.moderationIntent(t, active, "moderation.privacy_warning", nil)
	reply := f.moderationIntent(t, active, "reports.review_complete", report)
	conflict := f.moderationIntent(t, active, "moderation.safety_warning", nil)
	dormant := f.moderationIntent(t, inactive, "moderation.privacy_warning", nil)
	f.exec(t, `INSERT INTO public.in_app_notifications(event_id,recipient_id,type,account_warning_key,created_at,read_at)
		VALUES($1,$2,'account_warning','moderation.conduct_warning',now()-interval '1 day',now()-interval '1 hour')`, conflict, active)
	reader := caseMessageFixture{caseTestFixture: f}
	const row = `SELECT jsonb_build_array(to_jsonb(i),i.xmin::text)::text
		FROM public.in_app_notifications i WHERE event_id=$1`
	original := reader.erasurePushSnapshot(t, row, conflict)
	f.projectModeration(t, 3)
	assertCleanupDB(t, f, "incorrect warning/report key or privacy scope", `SELECT count(*)=2 AND bool_and(
		i.recipient_id=n.recipient_id AND i.created_at=n.created_at AND i.channel='in_app' AND i.case_id IS NULL
		AND i.assignment_id IS NULL AND i.read_at IS NULL AND n.delivered_at IS NOT NULL
		AND CASE WHEN n.id=$1 THEN i.type='account_warning' AND i.account_warning_key=n.message_key
			AND i.report_id IS NULL AND i.report_reply_key IS NULL
			ELSE i.type='report_reply' AND i.report_id=$3 AND i.report_reply_key=n.message_key AND i.account_warning_key IS NULL END)
		FROM public.in_app_notifications i JOIN public.moderation_notices n ON n.id=i.event_id WHERE n.id IN ($1,$2)`,
		warning, reply, report)
	assertCleanupDB(t, f, "conflict did not advance or inactive recipient leaked", `SELECT
		(SELECT delivered_at IS NOT NULL FROM public.moderation_notices WHERE id=$1)
		AND (SELECT delivered_at IS NULL FROM public.moderation_notices WHERE id=$2)
		AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE event_id=$2)
		AND NOT EXISTS(SELECT 1 FROM public.outbound_push_jobs p JOIN public.in_app_notifications i ON i.id=p.notification_id
			WHERE i.event_id IN ($1,$3,$4))`, conflict, dormant, warning, reply)
	if reader.erasurePushSnapshot(t, row, conflict) != original {
		t.Fatal("same-key conflict overwrote existing inbox content, read time or physical tuple")
	}
	f.projectModeration(t, 0)
	f.exec(t, "UPDATE public.identity_accounts SET status='active' WHERE id=$1", inactive)
	f.projectModeration(t, 1)
	assertCleanupDB(t, f, "reactivated recipient did not receive its pending notice", `SELECT EXISTS(
		SELECT 1 FROM public.in_app_notifications WHERE event_id=$1 AND recipient_id=$2)`, dormant, inactive)
}

func (f caseTestFixture) testModerationProjectionRollback(t *testing.T) {
	recipient := f.moderationAccount(t, "active")
	notice := f.moderationIntent(t, recipient, "moderation.safety_warning", nil)
	reader := caseMessageFixture{caseTestFixture: f}
	const row = "SELECT jsonb_build_array(to_jsonb(n),n.xmin::text)::text FROM public.moderation_notices n WHERE id=$1"
	original := reader.erasurePushSnapshot(t, row, notice)
	f.caseDDL(t, "CREATE SEQUENCE public.demo_projection_fault_witness")
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_projection_fault() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.id='%s' THEN
			IF NEW.delivered_at IS NULL OR OLD.delivered_at IS NOT NULL OR NOT EXISTS(
				SELECT 1 FROM public.in_app_notifications WHERE event_id=NEW.id AND recipient_id=NEW.recipient_id
					AND type='account_warning' AND account_warning_key=NEW.message_key AND created_at=NEW.created_at)
			THEN RAISE EXCEPTION USING ERRCODE='P1170',MESSAGE='DEMO projection effects did not both execute'; END IF;
			PERFORM nextval('public.demo_projection_fault_witness');
			RAISE EXCEPTION USING ERRCODE='P1171',MESSAGE='DEMO deferred projection failure after both writes';
		END IF;
		RETURN NULL;
	END
	$$`, notice))
	f.caseDDL(t, `CREATE CONSTRAINT TRIGGER demo_projection_fault AFTER UPDATE ON public.moderation_notices
		DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.demo_projection_fault()`)
	remove := func() { f.caseDDL(t, "DROP TRIGGER IF EXISTS demo_projection_fault ON public.moderation_notices") }
	t.Cleanup(func() {
		f.caseDDL(t, "DROP SEQUENCE public.demo_projection_fault_witness")
		f.caseDDL(t, "DROP FUNCTION public.demo_projection_fault()")
	})
	t.Cleanup(remove)
	var fault *pgconn.PgError
	if _, err := notifications.Outbox(f.db, nil, nil, moderation.ProjectionDeliveredMarker()).Moderation(f.ctx); !errors.As(err, &fault) || fault.Code != "P1171" {
		t.Fatalf("expected exact deferred SQLSTATE after both writes: %v", err)
	}
	assertCleanupDB(t, f, "missing nonrollback witness after both writes", "SELECT last_value=1 AND is_called FROM public.demo_projection_fault_witness")
	assertCleanupDB(t, f, "failed statement left a notice in the inbox", "SELECT NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE event_id=$1)", notice)
	if reader.erasurePushSnapshot(t, row, notice) != original {
		t.Fatal("the late failure changed the physical pending row")
	}
	remove()
	f.projectModeration(t, 1)
	f.projectModeration(t, 0)
	assertCleanupDB(t, f, "recovery did not project exactly once", "SELECT count(*)=1 FROM public.in_app_notifications WHERE event_id=$1", notice)
}

type moderationPollResult struct {
	count int
	err   error
}

func (f caseTestFixture) startModerationPoll(ctx context.Context) <-chan moderationPollResult {
	done := make(chan moderationPollResult, 1)
	go func() {
		count, err := notifications.Outbox(f.db, nil, nil, moderation.ProjectionDeliveredMarker()).Moderation(ctx)
		done <- moderationPollResult{count, err}
	}()
	return done
}

func (f caseTestFixture) testModerationProjectionBatch(t *testing.T) {
	recipient := f.moderationAccount(t, "active")
	f.exec(t, `INSERT INTO public.moderation_notices(id,recipient_id,message_key,created_at)
		SELECT ('0e117000-0000-0000-0000-'||lpad(i::text,12,'0'))::uuid,$1,'moderation.conduct_warning',
			'2026-01-01'::timestamptz+(i%3)*interval '1 second'
		FROM generate_series(34,1,-1) i`, recipient)
	var expected []string
	if err := f.db.QueryRow(f.ctx, `SELECT array_agg(id::text ORDER BY created_at,id)
		FROM public.moderation_notices WHERE recipient_id=$1`, recipient).Scan(&expected); err != nil || len(expected) != 34 {
		t.Fatalf("could not seed the ordered proof: %v", err)
	}
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_projection_batch() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.id='%s' THEN PERFORM pg_advisory_xact_lock(8611701); END IF;
		RETURN NULL;
	END
	$$`, expected[0]))
	f.caseDDL(t, `CREATE CONSTRAINT TRIGGER demo_projection_batch AFTER UPDATE ON public.moderation_notices
		DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.demo_projection_batch()`)
	t.Cleanup(func() {
		f.caseDDL(t, "DROP TRIGGER demo_projection_batch ON public.moderation_notices")
		f.caseDDL(t, "DROP FUNCTION public.demo_projection_batch()")
	})
	ctx, cancel := context.WithTimeout(f.ctx, 8*time.Second)
	defer cancel()
	gate, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback(f.ctx)
	if _, err := gate.Exec(ctx, "SELECT pg_advisory_xact_lock(8611701)"); err != nil {
		t.Fatal(err)
	}
	first := f.startModerationPoll(ctx)
	f.witnessModerationPoll(t, ctx, int32(gate.Conn().PgConn().PID()))
	second := f.startModerationPoll(ctx)
	if result := awaitSignalBarrier(t, ctx, second); result.err != nil || result.count != 16 {
		t.Fatalf("second poll failed to skip locked first batch: %+v", result)
	}
	assertCleanupDB(t, f, "second worker did not pick specifically the next ordered batch",
		`SELECT count(*)=16 AND bool_and(id::text=ANY($2)) FROM public.moderation_notices
		WHERE recipient_id=$1 AND delivered_at IS NOT NULL`, recipient, expected[16:32])
	assertCleanupDB(t, f, "uncommitted first batch leaked inbox rows",
		`SELECT count(*)=16 AND bool_and(event_id::text=ANY($2)) FROM public.in_app_notifications
		WHERE recipient_id=$1`, recipient, expected[16:32])
	if err := gate.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if result := awaitSignalBarrier(t, ctx, first); result.err != nil || result.count != 16 {
		t.Fatalf("first poll did not advance exactly 16: %+v", result)
	}
	assertCleanupDB(t, f, "first and second workers did not select the exact first 32",
		`SELECT count(*)=32 AND bool_and(id::text=ANY($2)) FROM public.moderation_notices
		WHERE recipient_id=$1 AND delivered_at IS NOT NULL`, recipient, expected[:32])
	f.projectModeration(t, 2)
	f.projectModeration(t, 0)
	assertCleanupDB(t, f, "the three polls did not leave one inbox row per notice",
		"SELECT count(*)=34 AND count(DISTINCT event_id)=34 FROM public.in_app_notifications WHERE recipient_id=$1", recipient)
}

func (f caseTestFixture) witnessModerationPoll(t *testing.T, ctx context.Context, holder int32) {
	t.Helper()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var blocked bool
		if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE $1::integer=ANY(pg_blocking_pids(pid)) AND wait_event_type='Lock'
			AND strpos(query,'WITH pending AS MATERIALIZED')>0)`, holder).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			return
		}
		select {
		case <-poll.C:
		case <-ctx.Done():
			t.Fatal("PostgreSQL did not show the actual moderation statement blocked by the gate")
		}
	}
}

func (f caseTestFixture) testModerationProjectionRecipientSnapshot(t *testing.T) {
	recipient := f.moderationAccount(t, "active")
	first := f.moderationIntent(t, recipient, "moderation.safety_warning", nil)
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_projection_snapshot() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.event_id='%s' THEN PERFORM pg_advisory_xact_lock(8611702); END IF;
		RETURN NEW;
	END
	$$`, first))
	f.caseDDL(t, `CREATE TRIGGER demo_projection_snapshot BEFORE INSERT ON public.in_app_notifications
		FOR EACH ROW EXECUTE FUNCTION public.demo_projection_snapshot()`)
	t.Cleanup(func() {
		f.caseDDL(t, "DROP TRIGGER demo_projection_snapshot ON public.in_app_notifications")
		f.caseDDL(t, "DROP FUNCTION public.demo_projection_snapshot()")
	})
	ctx, cancel := context.WithTimeout(f.ctx, 8*time.Second)
	defer cancel()
	gate, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback(f.ctx)
	if _, err := gate.Exec(ctx, "SELECT pg_advisory_xact_lock(8611702)"); err != nil {
		t.Fatal(err)
	}
	pending := f.startModerationPoll(ctx)
	f.witnessModerationPoll(t, ctx, int32(gate.Conn().PgConn().PID()))
	// This update must commit before the blocked statement can finish. The
	// notice is locked, but this account status change is not serialized by it.
	if _, err := f.db.Exec(ctx, "UPDATE public.identity_accounts SET status='suspended' WHERE id=$1", recipient); err != nil {
		t.Fatal(err)
	}
	second := f.moderationIntent(t, recipient, "moderation.privacy_warning", nil)
	if err := gate.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if result := awaitSignalBarrier(t, ctx, pending); result.err != nil || result.count != 1 {
		t.Fatalf("first statement did not preserve its active recipient snapshot: %+v", result)
	}
	f.projectModeration(t, 0)
	assertCleanupDB(t, f, "recipient state was rechecked in-flight or not checked by the next poll", `SELECT
		EXISTS(SELECT 1 FROM public.in_app_notifications WHERE event_id=$1 AND recipient_id=$3)
		AND (SELECT delivered_at IS NOT NULL FROM public.moderation_notices WHERE id=$1)
		AND (SELECT delivered_at IS NULL FROM public.moderation_notices WHERE id=$2)
		AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE event_id=$2)`, first, second, recipient)
}

// Run only from the configured worker smoke; do not call the projection
// from the test. This observes the compiled worker's actual composition.
func (f caseTestFixture) awaitConfiguredModerationProjection(t *testing.T, recipient string) {
	t.Helper()
	notice := f.moderationIntent(t, recipient, "moderation.safety_warning", nil)
	ctx, cancel := context.WithTimeout(f.ctx, 12*time.Second)
	defer cancel()
	poll := time.NewTicker(50 * time.Millisecond)
	defer poll.Stop()
	for {
		var projected bool
		if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.moderation_notices n
			JOIN public.in_app_notifications i ON i.event_id=n.id AND i.recipient_id=n.recipient_id
			WHERE n.id=$1 AND n.delivered_at IS NOT NULL AND i.type='account_warning'
			AND i.account_warning_key=n.message_key AND i.created_at=n.created_at)`, notice).Scan(&projected); err != nil {
			t.Fatal(err)
		}
		if projected {
			t.Log("configured worker projected the warning and advanced its delivered marker")
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("configured worker did not deliver its moderation notice")
		case <-poll.C:
		}
	}
}
