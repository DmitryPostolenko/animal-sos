package postgres

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/infrastructure/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	workforce "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type trackFixture struct {
	t  *testing.T
	db *pgxpool.Pool
}

func (f trackFixture) id(sql string, args ...any) pgtype.UUID {
	f.t.Helper()
	var result pgtype.UUID
	if err := f.db.QueryRow(f.t.Context(), sql, args...).Scan(&result); err != nil {
		f.t.Fatal(err)
	}
	return result
}

func (f trackFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(f.t.Context(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f trackFixture) assert(sql string, args ...any) {
	f.t.Helper()
	var ok bool
	if err := f.db.QueryRow(f.t.Context(), sql, args...).Scan(&ok); err != nil || !ok {
		f.t.Fatalf("unexpected TrackMedia database state, query %s: %v", sql, err)
	}
}

func (f trackFixture) registry(key string) string {
	f.t.Helper()
	var state string
	if err := f.db.QueryRow(f.t.Context(), `SELECT jsonb_build_array(to_jsonb(c),xmin::text)::text
		FROM public.media_object_cleanup c WHERE object_key=$1`, key).Scan(&state); err != nil {
		f.t.Fatal(err)
	}
	return state
}

func (f trackFixture) seed() (pgtype.UUID, pgtype.UUID, pgtype.UUID, pgtype.UUID) {
	f.t.Helper()
	const q = "INSERT INTO public.identity_accounts(email,locale) VALUES ('demo-'||gen_random_uuid()||'@example.invalid','en') RETURNING id"
	owner, peer := f.id(q), f.id(q)
	region := f.id(`INSERT INTO public.service_regions(name,polygon,timezone,locale)
		VALUES ('DEMO TrackMedia',ST_MakeEnvelope(0,0,1,1,4326),'UTC','en') RETURNING id`)
	const qCase = `INSERT INTO public.cases(author_id,client_request_id,create_digest,ugc_rules_version,region_id,animal_type,situation,
		observations,urgency,visibility,observed_at,created_at,updated_at)
		VALUES($1,gen_random_uuid(),decode(repeat('00',32),'hex'),'DEMO',$2,'dog','unknown','{}','standard','listed',
			now(),now(),now()) RETURNING id`
	return owner, peer, f.id(qCase, peer, region), f.id(qCase, peer, region)
}

func (f trackFixture) cleanup(key string, owner, incident pgtype.UUID, due time.Time) {
	f.t.Helper()
	f.exec(`INSERT INTO public.media_object_cleanup(object_key,case_id,owner_id,delete_after,write_until)
		VALUES($1,$2,$3,$4,clock_timestamp()+interval '3 hours')`, key, incident, owner, due)
}

func (f trackFixture) upload(key string, owner, incident pgtype.UUID) pgtype.UUID {
	f.t.Helper()
	return f.id(`INSERT INTO public.media_upload_sessions(case_id,owner_id,create_key,command_digest,content_type,byte_size,quarantine_key,expires_at)
		VALUES($1,$2,uuid_send(gen_random_uuid())||uuid_send(gen_random_uuid()),sha256('demo'),'image/jpeg',128,$3,now()+interval '1 hour')
		RETURNING id`, incident, owner, key)
}

func (f trackFixture) keys(job pgtype.UUID, want []string) {
	f.t.Helper()
	var got []string
	if err := f.db.QueryRow(f.t.Context(), `SELECT coalesce(array_agg(object_key ORDER BY object_key),'{}')
		FROM public.deletion_job_objects WHERE job_id=$1`, job).Scan(&got); err != nil {
		f.t.Fatal(err)
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		f.t.Fatalf("wrong distinct key set: got %v, want %v", got, want)
	}
}

func TestTrackMediaSetIntegration(t *testing.T) {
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
	for _, byAccount := range []bool{false, true} {
		name := "case"
		if byAccount {
			name = "account"
		}
		t.Run(name+"_bound_statement", func(t *testing.T) {
			_, db := cloneRecoveryDB(t, admin, base)
			trackFixture{t, db}.probeStatement(byAccount)
		})
		t.Run(name+"_intake_rollback_and_replay", func(t *testing.T) {
			_, db := cloneRecoveryDB(t, admin, base)
			trackFixture{t, db}.probeIntake(byAccount)
		})
	}
}

func (f trackFixture) probeStatement(byAccount bool) {
	f.t.Helper()
	owner, peer, incident, other := f.seed()
	t := f.t
	ctx := t.Context()
	jobAccount, jobCase, otherOwner, otherCase := pgtype.UUID{}, incident, owner, other
	if byAccount {
		jobAccount, jobCase, otherOwner, otherCase = owner, pgtype.UUID{}, peer, incident
	}
	const preexisting, late, early = "accepted/demo-existing", "accepted/demo-late", "accepted/demo-early"
	const control, shared, uploadOnly, sourceOnly = "accepted/demo-control", "quarantine/demo-shared", "quarantine/demo-upload", "accepted/demo-source"
	const processed, preview = "processed/demo-ready", "preview/demo-ready"
	earlier := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	future := earlier.Add(48 * time.Hour)
	for _, item := range []struct {
		key string
		due time.Time
	}{
		{preexisting, future}, {late, future}, {early, earlier}, {shared, future},
	} {
		f.cleanup(item.key, owner, incident, item.due)
	}
	f.cleanup(control, otherOwner, otherCase, future)
	f.upload(uploadOnly, owner, incident)
	f.upload("quarantine/demo-unrelated", otherOwner, otherCase)
	readyUpload := f.upload(shared, owner, incident)
	f.exec(`INSERT INTO public.case_media(upload_id,case_id,owner_id,source_key,processed_key,preview_key,processing_state,moderation_state,sensitivity)
		VALUES($1,$2,$3,$4,$5,$6,'ready','allowed_restricted','non_graphic')`, readyUpload, incident, owner, shared, processed, preview)
	leaseUpload := f.upload("quarantine/demo-lease-upload", owner, incident)
	var lease string
	if err := f.db.QueryRow(ctx, `INSERT INTO public.case_media(upload_id,case_id,owner_id,source_key,processing_state,moderation_state,sensitivity,lease_token,lease_until)
		VALUES($1,$2,$3,$4,'processing','allowed_restricted','non_graphic',gen_random_uuid(),clock_timestamp()+interval '1 hour')
		RETURNING lease_token::text`, leaseUpload, incident, owner, sourceOnly).Scan(&lease); err != nil {
		t.Fatal(err)
	}
	if byAccount {
		// A persisted token still contributes keys even if its deadline passed.
		f.exec("UPDATE public.case_media SET lease_until=clock_timestamp()-interval '1 second' WHERE upload_id=$1", leaseUpload)
	}
	// Selected by the media lease, not the registry scope; UPDATE joins by key.
	leasedProcessed := "processed/" + lease
	f.cleanup(leasedProcessed, otherOwner, otherCase, future)
	job := f.id(`INSERT INTO public.deletion_jobs(id,account_id,case_id,requested_at,cleanup_due_at,available_at)
		VALUES(gen_random_uuid(),$1,$2,now(),now()+interval '30 days',now()) RETURNING id`, jobAccount, jobCase)
	f.exec("INSERT INTO public.deletion_job_objects(job_id,object_key) VALUES($1,$2)", job, preexisting)
	f.exec(`CREATE TABLE public.demo_track_attempts(object_key text NOT NULL, statement_at timestamptz NOT NULL,
		seen_at timestamptz NOT NULL)`)
	f.exec(`CREATE FUNCTION public.demo_track_attempt() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		INSERT INTO public.demo_track_attempts VALUES (NEW.object_key,statement_timestamp(),clock_timestamp());
		RETURN NEW;
	END
	$$`)
	f.exec(`CREATE TRIGGER demo_track_attempt BEFORE INSERT ON public.deletion_job_objects
		FOR EACH ROW EXECUTE FUNCTION public.demo_track_attempt()`)
	stableConflict, stableForeign := f.registry(preexisting), f.registry(control)
	var before time.Time
	if err := f.db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&before); err != nil {
		t.Fatal(err)
	}
	run := func() {
		t.Helper()
		if err := pgx.BeginFunc(ctx, f.db, func(tx pgx.Tx) error {
			return postgres.Bind(tx, nil, nil, nil, nil, nil, nil, nil, nil, media.ErasureCleanupTracking()).TrackMedia(ctx, value.ID(job), value.ID(jobAccount), value.ID(jobCase))
		}); err != nil {
			t.Fatal(err)
		}
	}
	run()
	f.keys(job, []string{preexisting, late, early, shared, uploadOnly, sourceOnly, processed, preview,
		"quarantine/demo-lease-upload", leasedProcessed, "preview/" + lease})
	f.assert(`SELECT count(*)=3 AND bool_and(delete_after >= $2 AND delete_after <= clock_timestamp() AND write_until>delete_after)
		FROM public.media_object_cleanup WHERE object_key=ANY($1)`, []string{late, shared, leasedProcessed}, before)
	f.assert("SELECT delete_after=$2 FROM public.media_object_cleanup WHERE object_key=$1", early, earlier)
	// BEFORE INSERT also runs on conflicts. The shared key arrives once even
	// before conflict handling, and the live clock is no earlier than its
	// insert attempt and strictly after this statement's start.
	f.assert("SELECT count(*)=1 FROM public.demo_track_attempts WHERE object_key=$1", shared)
	f.assert("SELECT count(*)=1 FROM public.demo_track_attempts WHERE object_key=$1", preexisting)
	f.assert(`SELECT o.delete_after>=a.seen_at AND o.delete_after>a.statement_at
		FROM public.media_object_cleanup o JOIN public.demo_track_attempts a USING(object_key)
		WHERE o.object_key=$1`, late)
	f.assert("SELECT NOT EXISTS(SELECT 1 FROM public.media_object_cleanup WHERE object_key=$1)", uploadOnly)
	if f.registry(preexisting) != stableConflict || f.registry(control) != stableForeign {
		t.Fatal("preexisting link or unrelated registry row was rewritten")
	}
	f.exec("UPDATE public.media_object_cleanup SET delete_after=$2 WHERE object_key=$1", late, future)
	afterReset := f.registry(late)
	run()
	if f.registry(late) != afterReset {
		t.Fatal("second statement expedited an already-linked key")
	}
}

func (f trackFixture) probeIntake(byAccount bool) {
	f.t.Helper()
	t := f.t
	ctx := t.Context()
	owner, peer, incident, other := f.seed()
	jobAccount, jobCase, target, kind := pgtype.UUID{}, incident, incident, "delete_case"
	foreignOwner, foreignCase := owner, other
	if byAccount {
		jobAccount, jobCase, target, kind = owner, pgtype.UUID{}, owner, "delete_account"
		foreignOwner, foreignCase = peer, incident
	}
	const selected, foreign, fromUpload = "accepted/demo-intake", "accepted/demo-other", "quarantine/demo-intake"
	future := time.Now().UTC().Add(24 * time.Hour)
	f.cleanup(selected, owner, incident, future)
	f.cleanup(foreign, foreignOwner, foreignCase, future)
	f.upload(fromUpload, owner, incident)
	before, peerBefore := f.registry(selected), f.registry(foreign)
	path := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	journal, err := OpenJournal(path, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	service := New(f.db, journal, cases.Revocations, cases.ErasureJobs, notifications.CaseErasureInbox, workforce.ErasureGrants, media.Erasure, identity.ErasureStatus, cases.ErasureAccess, messaging.ErasureHistory, media.ErasureCleanupTracking(), cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), cases.ErasureSenderOutboxDelete())
	f.exec("CREATE SEQUENCE public.demo_track_media_witness")
	f.exec(fmt.Sprintf(`CREATE FUNCTION public.demo_track_media_witness() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.kind='%s' THEN
			IF NOT (SELECT count(*)=2 AND bool_and(o.object_key IN ('accepted/demo-intake','quarantine/demo-intake'))
					FROM public.deletion_job_objects o WHERE o.job_id=NEW.job_id)
				OR NOT EXISTS(SELECT 1 FROM public.media_object_cleanup WHERE object_key='accepted/demo-intake'
					AND delete_after >= NEW.recorded_at AND delete_after <= clock_timestamp() AND write_until>delete_after)
			THEN RAISE EXCEPTION USING ERRCODE='P1150',MESSAGE='DEMO expected tracking writes before journal'; END IF;
			PERFORM nextval('public.demo_track_media_witness');
			RAISE EXCEPTION USING ERRCODE='P1151',MESSAGE='DEMO pre-file journal failure';
		END IF;
		RETURN NEW;
	END
	$$`, kind))
	f.exec(`CREATE TRIGGER demo_track_media_witness BEFORE INSERT ON public.privacy_journal_entries
		FOR EACH ROW EXECUTE FUNCTION public.demo_track_media_witness()`)
	run := func() error {
		return pgx.BeginFunc(ctx, f.db, func(tx pgx.Tx) error {
			if byAccount {
				_, err := service.Bind(tx).StartAccount(ctx, value.ID(owner))
				return err
			}
			return service.Bind(tx).StartCase(ctx, value.ID(incident), value.ID(peer))
		})
	}
	var fault *pgconn.PgError
	if err := run(); !errors.As(err, &fault) || fault.Code != "P1151" {
		t.Fatalf("expected witnessed pre-file journal fault: %v", err)
	}
	f.assert("SELECT last_value=1 AND is_called FROM public.demo_track_media_witness")
	f.assert(`SELECT NOT EXISTS(SELECT 1 FROM public.deletion_jobs WHERE account_id=$1 OR case_id=$2)
		AND NOT EXISTS(SELECT 1 FROM public.privacy_journal_entries WHERE kind=$3 AND target_id=$4)
		AND NOT EXISTS(SELECT 1 FROM public.deletion_job_objects)
		AND (SELECT status='active' FROM public.identity_accounts WHERE id=$5)
		AND (SELECT visibility='listed' AND deletion_requested_at IS NULL FROM public.cases WHERE id=$6)`, jobAccount, jobCase, kind, target, owner, incident)
	records, err := journal.Records()
	if err != nil || len(records) != 0 || f.registry(selected) != before || f.registry(foreign) != peerBefore {
		t.Fatal("failure retained an object mutation, altered the control, or escaped to durable journal")
	}
	f.exec("DROP TRIGGER demo_track_media_witness ON public.privacy_journal_entries")
	if err := run(); err != nil {
		t.Fatal(err)
	}
	job := f.id("SELECT id FROM public.deletion_jobs WHERE account_id=$1 OR case_id=$2", jobAccount, jobCase)
	f.keys(job, []string{selected, fromUpload})
	f.assert(`SELECT o.delete_after>=j.requested_at AND o.delete_after<=clock_timestamp() AND o.write_until>o.delete_after
		FROM public.deletion_jobs j, public.media_object_cleanup o WHERE j.id=$1 AND o.object_key=$2`, job, selected)
	committed := f.registry(selected)
	if err := run(); err != nil {
		t.Fatal(err)
	}
	records, err = journal.Records()
	if err != nil || len(records) != 1 || records[0].Job != value.ID(job) || f.registry(selected) != committed || f.registry(foreign) != peerBefore {
		t.Fatal("replayed intake changed tracked state, foreign control or authenticated journal record")
	}
	f.keys(job, []string{selected, fromUpload})
}
