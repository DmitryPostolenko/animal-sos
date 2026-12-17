package postgres

import (
	"context"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	staff "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	drillVictim  = "00000000-0000-4000-8000-000000000011"
	drillStaff   = "00000000-0000-4000-8000-000000000012"
	drillOther   = "00000000-0000-4000-8000-000000000013"
	drillCase    = "00000000-0000-4000-8000-000000000031"
	drillControl = "00000000-0000-4000-8000-000000000032"
)

// The driver runs each phase as a separate container against one of two
// disposable databases. The archive and recovery are handled by the CLI.
func TestRestoreDrillFixture(t *testing.T) {
	phase := os.Getenv("ASOS_RESTORE_DRILL_PHASE")
	if phase == "" {
		t.Skip("requires isolated restore drill projects")
	}
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("invalid restore fixture database configuration")
	}
	database := "asos32_restored"
	if phase == "seed" || phase == "cutoff" || phase == "snapshot" || phase == "inventory" {
		database = "asos32_source"
	}
	if cfg.ConnConfig.Host != "postgres" || cfg.ConnConfig.Database != database || cfg.ConnConfig.User != "animalsos" {
		t.Fatal("restore fixtures require a disposable database")
	}
	ctx := t.Context()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("could not connect to restore fixture database")
	}
	defer pool.Close()
	assertDrill(t, pool, `SELECT postgis_version() <> '' AND current_database()=$1`, database)

	switch phase {
	case "seed":
		assertDrill(t, pool, `SELECT count(*)=0 FROM public.identity_accounts`)
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return seedRestoreDrill(ctx, tx) }); err != nil {
			t.Fatal("could not seed the restore fixture")
		}
		seedDrillMedia(t, pool)
	case "snapshot", "inventory":
		archiveDrillMedia(t, pool, phase)
	case "cutoff":
		assertDrillBaseline(t, pool)
		service := drillDeletionService(t, pool)
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return changeRestoreDrill(ctx, tx, service) }); err != nil {
			t.Fatal("could not record the post-backup changes")
		}
		restrictDrillMedia(t, pool)
	case "baseline":
		assertDrillBaseline(t, pool)
		assertDrill(t, pool, `SELECT count(*)=0 FROM public.privacy_journal_entries`)
	case "verify":
		assertDrillRevoked(t, pool)
		assertDrill(t, pool, `SELECT count(*)=2 AND bool_and(j.requested_at=r.recorded_at AND j.cleanup_due_at=j.requested_at+interval '30 days')
			FROM public.deletion_jobs j JOIN public.privacy_journal_entries r ON r.job_id=j.id`)
		assertDrill(t, pool, `SELECT count(*)=1 FROM public.operator_tasks WHERE case_id=$1 AND kind='assignment_handoff'`, drillCase)
	case "cleanup":
		cleanDrillMedia(t, pool)
		service := drillDeletionService(t, pool)
		for range 8 {
			if _, err := service.ProcessCleanup(ctx); err != nil {
				t.Fatal("could not finish the synthetic deletion cleanup")
			}
		}
		assertDrillRevoked(t, pool)
		assertDrill(t, pool, `SELECT status='deleted' AND email='deleted:'||id::text AND display_name IS NULL
			FROM public.identity_accounts WHERE id=$1`, drillVictim)
		assertDrill(t, pool, `SELECT private_data_erased_at IS NOT NULL FROM public.cases WHERE id=$1`, drillCase)
		assertDrill(t, pool, `SELECT count(*)=0 FROM public.case_private_details WHERE case_id=$1`, drillCase)
		assertDrill(t, pool, `SELECT count(*)=2 AND bool_and(status='completed') FROM public.deletion_jobs`)
	case "restore-objects", "verify-objects":
		assertDrillRevoked(t, pool)
		recoverDrillMedia(t, pool, phase == "restore-objects")
	default:
		t.Fatal("unknown restore drill fixture phase")
	}
}

func seedRestoreDrill(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO public.identity_accounts (id,email,locale,display_name) VALUES
		('00000000-0000-4000-8000-000000000011','demo-victim@example.invalid','en','DEMO animal reporter'),
		('00000000-0000-4000-8000-000000000012','demo-staff@example.invalid','en',NULL),
		('00000000-0000-4000-8000-000000000013','demo-unrelated@example.invalid','en',NULL);
		INSERT INTO public.service_regions (id,name,polygon,timezone,locale)
		VALUES ('00000000-0000-4000-8000-000000000021','DEMO restore',ST_MakeEnvelope(0,0,1,1,4326),'UTC','en');
		INSERT INTO public.regional_contacts(region_id,category,capabilities,organization_name,url,hours,verified_at,expires_at,is_demo)
		VALUES ('00000000-0000-4000-8000-000000000021','transport','{transport}','DEMO transport','https://example.invalid','[]',
			now(),now()+interval '1 day',true);
		INSERT INTO public.cases(id,author_id,client_request_id,create_digest,ugc_rules_version,region_id,
			animal_type,situation,observations,urgency,status,visibility,observed_at,created_at,updated_at) VALUES
		('00000000-0000-4000-8000-000000000031','00000000-0000-4000-8000-000000000013',gen_random_uuid(),decode(repeat('00',32),'hex'),
			'DEMO','00000000-0000-4000-8000-000000000021','dog','unknown','{}','unknown','accepted','listed',now(),now(),now()),
		('00000000-0000-4000-8000-000000000032','00000000-0000-4000-8000-000000000013',gen_random_uuid(),decode(repeat('00',32),'hex'),
			'DEMO','00000000-0000-4000-8000-000000000021','dog','unknown','{}','unknown','open','listed',now(),now(),now());
		INSERT INTO public.case_private_details(case_id,description,reporter_is_nearby) VALUES
		('00000000-0000-4000-8000-000000000031','DEMO private fixture',false);
		INSERT INTO public.case_assignments(case_id,responder_id,started_at) VALUES
		('00000000-0000-4000-8000-000000000031','00000000-0000-4000-8000-000000000012',now());
		INSERT INTO public.identity_families(account_id,device_id) SELECT id,gen_random_uuid() FROM public.identity_accounts;
		INSERT INTO public.push_devices(account_id,family_id,device_id,platform,locale,token_cipher,token_digest)
		SELECT account_id,id,device_id,'android','en','DEMO',decode(repeat('00',32),'hex')
		FROM public.identity_families WHERE account_id='00000000-0000-4000-8000-000000000013';
		INSERT INTO public.staff_grants(account_id,role) VALUES ('00000000-0000-4000-8000-000000000012','admin');
		INSERT INTO public.staff_sessions(account_id,token_digest,expires_at,step_up_until)
		VALUES ('00000000-0000-4000-8000-000000000012',decode(repeat('00',32),'hex'),now()+interval '1 day',now()+interval '1 minute');
	`)
	return err
}

func changeRestoreDrill(ctx context.Context, tx pgx.Tx, service *Service) error {
	var victim, incident, staff pgtype.UUID
	if err := victim.Scan(drillVictim); err != nil {
		return err
	}
	if err := incident.Scan(drillCase); err != nil {
		return err
	}
	if err := staff.Scan(drillStaff); err != nil {
		return err
	}
	if _, err := service.Bind(tx).StartAccount(ctx, value.ID(victim)); err != nil {
		return err
	}
	if err := service.Bind(tx).StartCase(ctx, value.ID(incident), value.ID(staff)); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE public.identity_families SET revoked_at=now(),device_id=NULL WHERE account_id='00000000-0000-4000-8000-000000000012';
		UPDATE public.staff_sessions SET revoked_at=now(),step_up_until=NULL WHERE account_id='00000000-0000-4000-8000-000000000012';
		UPDATE public.staff_grants SET revoked_at=now() WHERE account_id='00000000-0000-4000-8000-000000000012';
		UPDATE public.push_devices SET disabled_at=now(),token_cipher=NULL,token_digest=NULL,revision=revision+1
			WHERE account_id='00000000-0000-4000-8000-000000000013';
		UPDATE public.regional_contacts SET removed_at=now(),organization_name=NULL,url=NULL,capabilities='{}' WHERE is_demo;
		INSERT INTO public.identity_accounts(email,locale) VALUES ('demo-after-backup@example.invalid','en');
	`)
	return err
}

func assertDrillBaseline(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	assertDrill(t, pool, `SELECT status='active' FROM public.identity_accounts WHERE id=$1`, drillVictim)
	assertDrill(t, pool, `SELECT visibility='listed' AND deletion_requested_at IS NULL FROM public.cases WHERE id=$1`, drillCase)
	assertDrill(t, pool, `SELECT count(*)=3 AND bool_and(revoked_at IS NULL) FROM public.identity_families`)
	assertDrill(t, pool, `SELECT count(*)=1 AND bool_and(revoked_at IS NULL) FROM public.staff_sessions`)
}

func assertDrillRevoked(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	assertDrill(t, pool, `SELECT status IN ('deletion_pending','deleted') FROM public.identity_accounts WHERE id=$1`, drillVictim)
	assertDrill(t, pool, `SELECT status='active' FROM public.identity_accounts WHERE id=$1`, drillOther)
	assertDrill(t, pool, `SELECT visibility='listed' AND deletion_requested_at IS NULL FROM public.cases WHERE id=$1`, drillControl)
	assertDrill(t, pool, `SELECT visibility='hidden' AND deletion_requested_at IS NOT NULL FROM public.cases WHERE id=$1`, drillCase)
	assertDrill(t, pool, `SELECT count(*)=1 AND bool_and(ended_at IS NOT NULL) FROM public.case_assignments WHERE case_id=$1`, drillCase)
	assertDrill(t, pool, `SELECT count(*)=0 FROM public.identity_families WHERE account_id IN ($1,$2) AND revoked_at IS NULL`, drillVictim, drillStaff)
	assertDrill(t, pool, `SELECT count(*)=0 FROM public.staff_sessions WHERE account_id=$1 AND revoked_at IS NULL`, drillStaff)
	assertDrill(t, pool, `SELECT count(*)=0 FROM public.staff_grants WHERE account_id=$1 AND revoked_at IS NULL`, drillStaff)
	assertDrill(t, pool, `SELECT count(*)=1 AND bool_and(disabled_at IS NOT NULL AND token_cipher IS NULL AND token_digest IS NULL)
		FROM public.push_devices WHERE account_id=$1`, drillOther)
	assertDrill(t, pool, `SELECT count(*)=1 AND bool_and(removed_at IS NOT NULL AND organization_name IS NULL AND url IS NULL)
		FROM public.regional_contacts WHERE is_demo`)
	assertDrill(t, pool, `SELECT count(*)=0 FROM public.identity_accounts WHERE email='demo-after-backup@example.invalid'`)
}

func drillDeletionService(t *testing.T, pool *pgxpool.Pool) *Service {
	t.Helper()
	root := os.Getenv("DELETION_JOURNAL_DIR")
	var key [32]byte
	body, err := os.ReadFile(os.Getenv("DELETION_JOURNAL_KEY_FILE"))
	if err != nil {
		t.Fatal("could not read the synthetic journal key")
	}
	n, err := hex.Decode(key[:], []byte(strings.TrimSpace(string(body))))
	if err != nil || n != len(key) {
		t.Fatal("invalid synthetic journal key")
	}
	journal, err := OpenJournal(root, key)
	if err != nil {
		t.Fatal("could not open the synthetic restore journal")
	}
	return New(pool, journal, cases.Revocations, cases.ErasureJobs, notifications.CaseErasureInbox, staff.ErasureGrants, media.Erasure, identity.ErasureStatus, cases.ErasureAccess, messaging.ErasureHistory, media.ErasureCleanupTracking(), cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), cases.ErasureSenderOutboxDelete())
}

func assertDrill(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	var matches bool
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&matches); err != nil || !matches {
		t.Fatalf("restore fixture invariant failed: %s", sql)
	}
}
