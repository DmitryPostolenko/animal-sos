package postgres

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/domain"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	workforce "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The opt-in harness needs a dedicated migrated PostGIS template with no other
// connections. It creates two disposable databases; no API or delivery worker runs.
func TestReplayRestoredSnapshot(t *testing.T) {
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
	sourceName, source := cloneRecoveryDB(t, admin, base)
	id := func(query string, args ...any) pgtype.UUID {
		t.Helper()
		var result pgtype.UUID
		if err := source.QueryRow(t.Context(), query, args...).Scan(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	const account = "INSERT INTO public.identity_accounts(email,locale) VALUES ($1,'en') RETURNING id"
	victim := id(account, "demo-victim@example.invalid")
	staff := id(account, "demo-staff@example.invalid")
	reporter := id(account, "demo-author@example.invalid")
	region := id(`INSERT INTO public.service_regions(name,polygon,timezone,locale)
		VALUES ('DEMO recovery',ST_MakeEnvelope(0,0,1,1,4326),'UTC','en') RETURNING id`)
	contact := id(`INSERT INTO public.regional_contacts
		(region_id,category,capabilities,organization_name,url,hours,verified_at,expires_at,is_demo)
		VALUES ($1,'transport','{transport}','DEMO transport','https://example.invalid','[]',
			now(),now()+interval '1 day',true) RETURNING id`, region)
	incident := id(`INSERT INTO public.cases(author_id,client_request_id,create_digest,ugc_rules_version,region_id,
		animal_type,situation,observations,urgency,status,visibility,observed_at,created_at,updated_at)
		VALUES ($1,gen_random_uuid(),decode(repeat('00',32),'hex'),'DEMO',$2,'dog','unknown','{}','unknown',
			'accepted','listed',now(),now(),now()) RETURNING id`, reporter, region)
	history := id(`INSERT INTO public.cases(author_id,client_request_id,create_digest,ugc_rules_version,region_id,
		animal_type,situation,observations,urgency,status,visibility,observed_at,created_at,updated_at,chat_moderation_revision)
		VALUES ($1,gen_random_uuid(),decode(repeat('00',32),'hex'),'DEMO',$2,'dog','unknown','{}','unknown',
			'open','listed',now(),now(),now(),7) RETURNING id`, reporter, region)
	historicalAssignment := id(`INSERT INTO public.case_assignments(case_id,responder_id,started_at,ended_at,end_reason)
		VALUES ($1,$2,now()-interval '2 days',now()-interval '1 day','DEMO ended shift') RETURNING id`, history, victim)
	historicalEvent := id(`INSERT INTO public.case_events(case_id,sequence,type,visibility_class,created_at)
		VALUES ($1,1,'message_sent','staff',now()) RETURNING id`, history)
	id(`INSERT INTO public.case_messages(id,case_id,assignment_id,event_id,sender_id,client_message_id,command_digest,plain_text,sent_at)
		VALUES (gen_random_uuid(),$1,$2,$3,$4,gen_random_uuid(),decode(repeat('00',32),'hex'),'DEMO historical message',now()) RETURNING id`,
		history, historicalAssignment, historicalEvent, victim)
	photo := id(`WITH keys AS (SELECT gen_random_uuid() AS upload, gen_random_uuid() AS photo),
		inserted AS (
			INSERT INTO public.media_upload_sessions(id,case_id,owner_id,create_key,command_digest,content_type,byte_size,attached_id,quarantine_key,expires_at)
			SELECT upload,$1,$2,sha256(uuid_send(upload)),sha256(uuid_send(upload)),'image/jpeg',128,photo,'quarantine/'||photo,now()+interval '1 hour'
			FROM keys RETURNING *
		)
		INSERT INTO public.case_media(id,upload_id,case_id,owner_id,source_key,processed_key,preview_key,processing_state,moderation_state,sensitivity)
		SELECT attached_id,id,case_id,owner_id,quarantine_key,'processed/'||attached_id,'preview/'||attached_id,'ready','allowed_restricted','non_graphic'
		FROM inserted RETURNING id`, incident, reporter)
	assignment := id(`INSERT INTO public.case_assignments(case_id,responder_id,started_at)
		VALUES ($1,$2,now()) RETURNING id`, incident, staff)
	event := id(`INSERT INTO public.case_events(case_id,sequence,type,visibility_class,created_at)
		VALUES ($1,1,'created','staff',now()) RETURNING id`, incident)
	caseNotice := id(`INSERT INTO public.in_app_notifications(event_id,case_id,recipient_id,type)
		VALUES($1,$2,$3,'case_status_changed') RETURNING id`, event, incident, reporter)
	standalone := id(`INSERT INTO public.in_app_notifications(event_id,recipient_id,type,account_warning_key)
		VALUES(gen_random_uuid(),$1,'account_warning','moderation.safety_warning') RETURNING id`, reporter)
	victimInbox := id(`INSERT INTO public.in_app_notifications(event_id,recipient_id,type,account_warning_key)
		VALUES(gen_random_uuid(),$1,'account_warning','moderation.safety_warning') RETURNING id`, victim)
	caseJob := id(`INSERT INTO public.outbox_jobs(event_id,kind,dedup_key,available_at,status,attempts,lease_until,lease_token)
		VALUES ($1::uuid,'evaluate_case_dispatch','demo_recovery_dispatch:'||$1::uuid::text,now(),'leased',1,now()+interval '1 hour',gen_random_uuid())
		RETURNING id`, event)
	const family = "INSERT INTO public.identity_families(account_id,device_id) VALUES ($1,gen_random_uuid()) RETURNING id"
	victimFamily := id(family, victim)
	otherFamily := id(family, reporter)
	pushFamily := id(family, staff)
	device := id(`INSERT INTO public.push_devices(account_id,family_id,device_id,platform,locale,token_cipher,token_digest)
		SELECT account_id,id,device_id,'android','en','DEMO',decode(repeat('00',32),'hex')
		FROM public.identity_families WHERE id=$1 RETURNING id`, pushFamily)
	grant := id("INSERT INTO public.staff_grants(account_id,role) VALUES ($1,'admin') RETURNING id", staff)
	victimAdminGrant := id("INSERT INTO public.staff_grants(account_id,role) VALUES ($1,'admin') RETURNING id", victim)
	victimModGrant := id(`INSERT INTO public.staff_grants(account_id,role,region_id)
		VALUES ($1,'moderator',$2) RETURNING id`, victim, region)
	reporterActiveGrant := id("INSERT INTO public.staff_grants(account_id,role) VALUES ($1,'admin') RETURNING id", reporter)
	session := id(`INSERT INTO public.staff_sessions(account_id,token_digest,expires_at,step_up_until)
		VALUES ($1,decode(repeat('00',32),'hex'),now()+interval '1 day',now()+interval '1 minute') RETURNING id`, reporter)

	const restoredAccountObject = "accepted/demo-recovery-account-object"
	trackFixture{t, source}.cleanup(restoredAccountObject, victim, history, time.Now().UTC().Add(24*time.Hour))
	source.Close()
	_, recovered := cloneRecoveryDB(t, admin, sourceName)
	source = openRecoveryDB(t, admin, sourceName)
	root := filepath.Join(t.TempDir(), "journal")
	if err = os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	journal, err := OpenJournal(root, [32]byte{42})
	if err != nil {
		t.Fatal(err)
	}

	producer := New(source, journal, cases.Revocations, cases.ErasureJobs, notifications.CaseErasureInbox, workforce.ErasureGrants, media.Erasure, identity.ErasureStatus, cases.ErasureAccess, messaging.ErasureHistory, media.ErasureCleanupTracking(), cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), cases.ErasureSenderOutboxDelete())
	err = pgx.BeginFunc(t.Context(), source, func(tx pgx.Tx) error {
		if _, err := producer.Bind(tx).StartAccount(t.Context(), value.ID(victim)); err != nil {
			return err
		}
		return producer.Bind(tx).StartCase(t.Context(), value.ID(incident), value.ID(staff))
	})
	if err != nil {
		t.Fatal(err)
	}
	exec := func(db *pgxpool.Pool, query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(source, "UPDATE public.identity_families SET revoked_at=now(),device_id=NULL WHERE id=$1", otherFamily)
	exec(source, "UPDATE public.staff_sessions SET revoked_at=now(),step_up_until=NULL WHERE id=$1", session)
	exec(source, "UPDATE public.staff_grants SET revoked_at=now() WHERE id=$1", grant)
	exec(source, "UPDATE public.push_devices SET disabled_at=now(),token_cipher=NULL,token_digest=NULL,revision=revision+1 WHERE id=$1", device)
	exec(source, `UPDATE public.regional_contacts SET removed_at=now(),organization_name=NULL,url=NULL,capabilities='{}' WHERE id=$1`, contact)
	if _, err := producer.FlushJournal(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Historical records and targets first created after the snapshot can coexist
	// with requests produced by the current service.
	absent := id("SELECT gen_random_uuid()")
	job := id("SELECT gen_random_uuid()")
	absentRecord := domain.Record{Version: domain.Version, ID: value.ID(job), Job: value.ID(job), Kind: "delete_account", Target: value.ID(absent),
		At: time.Now().UTC().Truncate(time.Microsecond)}
	if err := journal.Write(absentRecord); err != nil {
		t.Fatal(err)
	}
	replay := New(recovered, journal, cases.Revocations, cases.ErasureJobs, notifications.CaseErasureInbox, workforce.ErasureGrants, media.Erasure, identity.ErasureStatus, cases.ErasureAccess, messaging.ErasureHistory, media.ErasureCleanupTracking(), cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), cases.ErasureSenderOutboxDelete())
	check := func(query string, args ...any) {
		t.Helper()
		var ok bool
		if err := recovered.QueryRow(t.Context(), query, args...).Scan(&ok); err != nil || !ok {
			t.Fatalf("unexpected recovered state for %s: %v", query, err)
		}
	}
	assertRejected := func() {
		t.Helper()
		if err := replay.ReplayJournal(t.Context()); err == nil {
			t.Fatal("invalid recovery input was accepted")
		}
		check("SELECT status='active' FROM public.identity_accounts WHERE id=$1", victim)
		check("SELECT chat_moderation_revision=7 AND visibility='listed' FROM public.cases WHERE id=$1", history)
		check("SELECT count(*)=2 AND bool_and(revoked_at IS NULL) FROM public.staff_grants WHERE id IN ($1,$2)", victimAdminGrant, victimModGrant)
		check("SELECT processing_state='ready' AND processed_key IS NOT NULL AND preview_key IS NOT NULL FROM public.case_media WHERE id=$1", photo)
		check("SELECT visibility='listed' FROM public.cases WHERE id=$1", incident)
		check("SELECT count(*)=3 FROM public.in_app_notifications WHERE id IN ($1,$2,$3)", caseNotice, standalone, victimInbox)
		check("SELECT status='leased' AND lease_until IS NOT NULL AND lease_token IS NOT NULL FROM public.outbox_jobs WHERE id=$1", caseJob)
	}
	badID := id("SELECT gen_random_uuid()")
	badFile := filepath.Join(root, badID.String()+".record")
	if err := os.WriteFile(badFile, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	assertRejected()
	if err := os.Remove(badFile); err != nil {
		t.Fatal(err)
	}
	conflict := absentRecord
	conflict.ID, conflict.Job = value.ID(badID), value.ID(badID)
	if err := journal.Write(conflict); err != nil {
		t.Fatal(err)
	}
	assertRejected()
	if err := os.Remove(badFile); err != nil {
		t.Fatal(err)
	}
	exec(recovered, `INSERT INTO public.privacy_journal_entries(id,kind,target_id,recorded_at,mirrored_at)
		VALUES ($1,'revoke_staff_session',$2,now(),now())`, badID, absent)
	assertRejected()
	exec(recovered, "DELETE FROM public.privacy_journal_entries WHERE id=$1", badID)
	exec(recovered, `INSERT INTO public.deletion_jobs(id,account_id,requested_at,cleanup_due_at,available_at)
		VALUES ($1,$2,now(),now()+interval '30 days',now())`, badID, victim)
	assertRejected()
	exec(recovered, "DELETE FROM public.deletion_jobs WHERE id=$1", badID)
	check("SELECT count(*)=0 FROM public.privacy_journal_entries")

	var replayStarted time.Time
	if err := recovered.QueryRow(t.Context(), "SELECT clock_timestamp()").Scan(&replayStarted); err != nil {
		t.Fatal("could not anchor recovery to the database clock")
	}
	var firstTaskDue time.Time
	var firstVictimGrants, firstMediaRegistry, firstMediaLinks string
	for i := range 2 {
		if err := replay.ReplayJournal(t.Context()); err != nil {
			t.Fatal(err)
		}
		check("SELECT status='deletion_pending' FROM public.identity_accounts WHERE id=$1", victim)
		check("SELECT count(*)=0 FROM public.identity_accounts WHERE id=$1", absent)
		check(`SELECT count(*)=2 AND bool_and(revoked_at IS NOT NULL AND device_id IS NULL)
			FROM public.identity_families WHERE id IN ($1,$2)`, victimFamily, otherFamily)
		check("SELECT revoked_at IS NULL FROM public.identity_families WHERE id=$1", pushFamily)
		check("SELECT revoked_at IS NOT NULL AND step_up_until IS NULL FROM public.staff_sessions WHERE id=$1", session)
		check("SELECT revoked_at IS NOT NULL FROM public.staff_grants WHERE id=$1", grant)
		// The main account record precedes its triggered grant journal entries;
		// account intake uses the recovery database clock, not each source time.
		check(`SELECT count(*)=2 AND bool_and(g.revoked_at IS NOT NULL AND g.revoked_at >= $3 AND g.revoked_at <= clock_timestamp())
			FROM public.staff_grants g JOIN public.privacy_journal_entries j
				ON j.kind='revoke_staff_grant' AND j.target_id=g.id
			WHERE g.id IN ($1,$2)`, victimAdminGrant, victimModGrant, replayStarted)
		check("SELECT revoked_at IS NULL FROM public.staff_grants WHERE id=$1", reporterActiveGrant)
		var victimGrants string
		if err := recovered.QueryRow(t.Context(), `SELECT jsonb_agg(jsonb_build_array(id,revoked_at,xmin::text) ORDER BY id)::text
			FROM public.staff_grants WHERE id IN ($1,$2)`, victimAdminGrant, victimModGrant).Scan(&victimGrants); err != nil ||
			(i > 0 && victimGrants != firstVictimGrants) {
			t.Fatal("journal replay changed either recovered grant's timestamp or physical row")
		}
		firstVictimGrants = victimGrants
		check("SELECT disabled_at IS NOT NULL AND token_cipher IS NULL AND token_digest IS NULL AND revision=2 FROM public.push_devices WHERE id=$1", device)
		check(`SELECT removed_at IS NOT NULL AND organization_name IS NULL AND name IS NULL AND url IS NULL
			AND phone IS NULL AND cardinality(capabilities)=0 AND hours='[]'::jsonb FROM public.regional_contacts WHERE id=$1`, contact)
		check("SELECT processing_state='deleted' AND processed_key IS NULL AND preview_key IS NULL FROM public.case_media WHERE id=$1", photo)
		check(`SELECT EXISTS(SELECT 1 FROM public.deletion_job_objects o JOIN public.deletion_jobs j ON j.id=o.job_id
			JOIN public.media_object_cleanup c USING(object_key) WHERE j.account_id=$1 AND o.object_key=$3
				AND c.delete_after >= $4 AND c.delete_after<=clock_timestamp())
			AND EXISTS(SELECT 1 FROM public.deletion_job_objects o JOIN public.deletion_jobs j ON j.id=o.job_id
				WHERE j.case_id=$2 AND o.object_key='quarantine/'||$5::uuid::text)
			AND NOT EXISTS(SELECT 1 FROM public.deletion_job_objects o JOIN public.deletion_jobs j ON j.id=o.job_id
				WHERE (j.case_id=$2 AND o.object_key=$3) OR (j.account_id=$1 AND o.object_key='quarantine/'||$5::uuid::text))`,
			victim, incident, restoredAccountObject, replayStarted, photo)
		registry := (trackFixture{t, recovered}).registry(restoredAccountObject)
		var links string
		if err := recovered.QueryRow(t.Context(), `SELECT jsonb_agg(jsonb_build_array(to_jsonb(o),o.xmin::text)
			ORDER BY o.job_id,o.object_key)::text FROM public.deletion_job_objects o
			JOIN public.deletion_jobs j ON j.id=o.job_id WHERE j.account_id=$1 OR j.case_id=$2`, victim, incident).Scan(&links); err != nil ||
			(i > 0 && (registry != firstMediaRegistry || links != firstMediaLinks)) {
			t.Fatal("second journal replay rewrote a track link or the cleanup registry")
		}
		firstMediaRegistry, firstMediaLinks = registry, links
		check("SELECT visibility='hidden' AND deletion_requested_at IS NOT NULL AND chat_moderation_revision=0 FROM public.cases WHERE id=$1", incident)
		check("SELECT chat_moderation_revision=8 AND visibility='listed' AND deletion_requested_at IS NULL FROM public.cases WHERE id=$1", history)
		check(`SELECT NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id IN ($1,$4))
			AND EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$2 AND recipient_id=$3 AND case_id IS NULL)`,
			caseNotice, standalone, reporter, victimInbox)
		check("SELECT ended_at IS NOT NULL FROM public.case_assignments WHERE id=$1", assignment)
		check(`SELECT count(*)=1 AND bool_and(t.region_id=c.region_id AND t.dispatch_generation=c.dispatch_generation
			AND t.activity_version=0 AND t.resolved_at IS NULL AND t.due_at >= $2 AND t.due_at <= clock_timestamp())
			FROM public.operator_tasks t JOIN public.cases c ON c.id=t.case_id
			WHERE t.case_id=$1 AND t.kind='account_deletion_review'`, incident, replayStarted)
		var due time.Time
		if err := recovered.QueryRow(t.Context(), `SELECT due_at FROM public.operator_tasks
			WHERE case_id=$1 AND kind='account_deletion_review'`, incident).Scan(&due); err != nil || (i > 0 && !due.Equal(firstTaskDue)) {
			t.Fatal("ledger replay changed the original recovered review deadline")
		}
		firstTaskDue = due
		check(`SELECT status='superseded' AND attempts=1 AND lease_until IS NULL AND lease_token IS NULL
			AND last_error_code='GRANT_OR_EVENT_STALE' FROM public.outbox_jobs WHERE id=$1`, caseJob)
		check("SELECT count(*)=1 AND bool_and(actor_id IS NULL) FROM public.case_events WHERE assignment_id=$1 AND type='assignment_released'", assignment)
		check(`SELECT count(*)=2 AND bool_and(j.requested_at=r.recorded_at AND j.cleanup_due_at=j.requested_at+interval '30 days')
			FROM public.deletion_jobs j JOIN public.privacy_journal_entries r ON r.job_id=j.id`)
		check("SELECT count(*)=11 AND bool_and(mirrored_at IS NOT NULL) FROM public.privacy_journal_entries")
	}
}

func cloneRecoveryDB(t *testing.T, admin *pgxpool.Pool, template string) (string, *pgxpool.Pool) {
	t.Helper()
	var name string
	if err := admin.QueryRow(t.Context(), "SELECT 'demo_recovery_'||replace(gen_random_uuid()::text,'-','')").Scan(&name); err != nil {
		t.Fatal(err)
	}
	database := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+database+" TEMPLATE "+pgx.Identifier{template}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+database); err != nil {
			t.Error(err)
		}
	})
	return name, openRecoveryDB(t, admin, name)
}

func openRecoveryDB(t *testing.T, admin *pgxpool.Pool, name string) *pgxpool.Pool {
	t.Helper()
	config := admin.Config()
	config.ConnConfig.Database = name
	db, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}
