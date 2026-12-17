package integration

import (
	"errors"
	"os"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/wiring/postgres"
	erasure "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	deletion "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/wiring/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	objects "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	mediaPG "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/wiring/postgres"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/wiring/postgres"
	staff "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDeletionCleanupIntegration(t *testing.T) {
	if os.Getenv("ASOS_DELETION_CLEANUP") != "1" {
		t.Skip("requires an empty disposable PostGIS database with manual workers")
	}
	db, err := pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	f := caseTestFixture{fixture: fixture{ctx: t.Context(), db: db}, regionID: newID(t)}
	assertCleanupDB(t, f, "requires a fresh disposable database", `SELECT NOT EXISTS(SELECT 1 FROM public.identity_accounts)
		AND NOT EXISTS(SELECT 1 FROM public.media_object_cleanup) AND NOT EXISTS(SELECT 1 FROM public.deletion_jobs)
		AND NOT EXISTS(SELECT 1 FROM public.staff_audit_events)`)
	f.exec(t, `INSERT INTO public.service_regions(id,name,polygon,timezone,locale) VALUES($1,'DEMO retention',
		ST_GeomFromText('POLYGON ((0 0,1 0,1 1,0 1,0 0))',4326),'Etc/UTC','en')`, f.regionID)
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	journal, err := deletion.OpenJournal(root, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	service := deletion.New(db, journal, cases.Revocations, cases.ErasureJobs, notifications.CaseErasureInbox, staff.ErasureGrants, mediaPG.Erasure, identity.ErasureStatus, cases.ErasureAccess, messaging.ErasureHistory, mediaPG.ErasureCleanupTracking(), cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), cases.ErasureSenderOutboxDelete())
	owner, peer := newID(t), newID(t)
	f.exec(t, `INSERT INTO public.identity_accounts(id,email,display_name,locale)
		VALUES($1,$2,'DEMO reporter','en'),($3,$4,'DEMO peer','bg')`, owner, demoEmail(t), peer, demoEmail(t))
	ownerGrant, peerGrant := newID(t), newID(t)
	f.exec(t, `INSERT INTO public.staff_grants(id,account_id,role,region_id)
		VALUES($1,$2,'moderator',$3),($4,$5,'moderator',$3)`, ownerGrant, owner, f.regionID, peerGrant, peer)
	authored := cleanupCase(t, f, owner)
	other := cleanupCase(t, f, peer)
	f.exec(t, `INSERT INTO public.case_events(case_id,sequence,type,actor_id,visibility_class,safe_payload,private_note,created_at)
		VALUES($1,1,'created',$2,'staff','{"legacy":"DEMO private event"}','DEMO note',clock_timestamp())`, authored, owner)
	caseNotice, standalone, ownerInbox := newID(t), newID(t), newID(t)
	f.exec(t, `INSERT INTO public.in_app_notifications(id,event_id,recipient_id,type,account_warning_key)
		VALUES($1,gen_random_uuid(),$2,'account_warning','moderation.safety_warning')`, ownerInbox, owner)
	f.exec(t, `INSERT INTO public.in_app_notifications(id,event_id,case_id,recipient_id,type)
		SELECT $2,id,case_id,$3,'case_status_changed' FROM public.case_events WHERE case_id=$1 AND type='created'`, authored, caseNotice, peer)
	f.exec(t, `INSERT INTO public.in_app_notifications(id,event_id,recipient_id,type,account_warning_key)
		VALUES($1,gen_random_uuid(),$2,'account_warning','moderation.safety_warning')`, standalone, peer)
	assertCleanupDB(t, f, "missing other-recipient case and account-only inbox controls",
		"SELECT count(*)=2 FROM public.in_app_notifications WHERE id IN ($1,$2)", caseNotice, standalone)
	outboxJob := newID(t)
	f.exec(t, `INSERT INTO public.outbox_jobs(id,event_id,kind,dedup_key,available_at)
		SELECT $2,id,'evaluate_case_dispatch','demo_erasure_dispatch:'||id::text,now()
		FROM public.case_events WHERE case_id=$1 AND type='created'`, authored, outboxJob)
	f.exec(t, `INSERT INTO public.staff_audit_events(action,target_type,target_id,reason) VALUES('read_private','case',$1,'DEMO private reason')`, authored)
	f.exec(t, `INSERT INTO public.identity_families(account_id,device_id) VALUES($1,gen_random_uuid())`, owner)
	// A former responder can have contributed to a still-active third-party case.
	assignment := newID(t)
	f.exec(t, `INSERT INTO public.case_assignments(id,case_id,responder_id,started_at,ended_at,end_reason)
		VALUES($1,$2,$3,now()-interval '2 days',now()-interval '1 day','DEMO end reason')`, assignment, other, owner)
	for i, sender := range []string{owner, peer} {
		event := newID(t)
		f.exec(t, `INSERT INTO public.case_events(id,case_id,sequence,type,actor_id,visibility_class,created_at)
			VALUES($1,$2,$3,'message_sent',$4,'staff',now())`, event, other, i+1, sender)
		f.exec(t, `INSERT INTO public.case_messages(id,case_id,assignment_id,event_id,sender_id,client_message_id,command_digest,plain_text,sent_at)
			VALUES(gen_random_uuid(),$1,$2,$3,$4,gen_random_uuid(),decode(repeat('00',32),'hex'),'DEMO private chat',now())`,
			other, assignment, event, sender)
	}
	report := newID(t)
	f.exec(t, `INSERT INTO public.reports(id,reporter_id,region_id,case_id,target_type,target_id,category,explanation)
		VALUES($1,$2,$3,$4,'case',$4,'other','DEMO explanation')`, report, peer, f.regionID, authored)
	decision := newID(t)
	f.exec(t, `INSERT INTO public.report_decisions(id,report_id,action,actor_id,reason) VALUES($1,$2,'dismiss',$3,'DEMO reason')`, decision, report, peer)
	f.exec(t, `INSERT INTO public.report_appeals(report_id,decision_id,explanation) VALUES($1,$2,'DEMO appeal')`, report, decision)

	// This accepted candidate was staged but never attached to any media row.
	late := "accepted/" + newID(t)
	f.exec(t, `INSERT INTO public.media_object_cleanup(object_key,case_id,owner_id,write_until,delete_after)
		VALUES($1,$2,$3,now()+interval '1 hour',now()+interval '1 hour')`, late, authored, owner)
	legacy := "preview/" + newID(t)
	f.exec(t, `INSERT INTO public.media_object_cleanup(object_key,write_until,delete_after) VALUES($1,now()+interval '2 hours',now()+interval '2 hours')`, legacy)
	store, err := media.NewLocalStore(t.TempDir(), "https://localhost", [32]byte{2})
	if err != nil {
		t.Fatal(err)
	}
	var account pgtype.UUID
	if err := account.Scan(owner); err != nil {
		t.Fatal(err)
	}
	var receipt erasure.Receipt
	err = pgx.BeginFunc(f.ctx, db, func(tx pgx.Tx) error {
		var err error
		receipt, err = service.Bind(tx).StartAccount(f.ctx, value.ID(account))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	job := pgtype.UUID(receipt.ID)
	assertCleanupDB(t, f, "account intake did not advance the historical message case once",
		"SELECT chat_moderation_revision=1 AND visibility='listed' AND deletion_requested_at IS NULL FROM public.cases WHERE id=$1", other)
	assertCleanupDB(t, f, "direct account intake missed the target grant or changed the peer's grant",
		`SELECT EXISTS(SELECT 1 FROM public.staff_grants g JOIN public.privacy_journal_entries j
			ON j.kind='revoke_staff_grant' AND j.target_id=g.id WHERE g.id=$1 AND g.revoked_at IS NOT NULL)
		AND EXISTS(SELECT 1 FROM public.staff_grants WHERE id=$2 AND revoked_at IS NULL)
		AND NOT EXISTS(SELECT 1 FROM public.privacy_journal_entries WHERE kind='revoke_staff_grant' AND target_id=$2)`,
		ownerGrant, peerGrant)
	assertCleanupDB(t, f, "missed unattached media candidate", `SELECT EXISTS(SELECT 1 FROM public.deletion_job_objects WHERE job_id=$1 AND object_key=$2)`, job, late)
	assertCleanupDB(t, f, "failed to fence identity and coordination before cleanup", `SELECT EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=$1 AND status='deletion_pending')
		AND EXISTS(SELECT 1 FROM public.identity_families WHERE account_id=$1 AND revoked_at IS NOT NULL)
		AND EXISTS(SELECT 1 FROM public.operator_tasks t JOIN public.cases c ON c.id=t.case_id
			WHERE t.case_id=$2 AND t.kind='account_deletion_review' AND t.resolved_at IS NULL
			AND t.region_id=c.region_id AND t.dispatch_generation=c.dispatch_generation AND t.activity_version=0 AND t.due_at IS NOT NULL)
		AND EXISTS(SELECT 1 FROM public.outbox_jobs WHERE id=$3 AND status='superseded'
			AND lease_token IS NULL AND lease_until IS NULL AND last_error_code='GRANT_OR_EVENT_STALE')
		AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$4)
		AND EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$5 AND recipient_id<>$1 AND case_id IS NULL)
		AND NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$6)`,
		owner, authored, outboxJob, caseNotice, standalone, ownerInbox)

	err = pgx.BeginFunc(f.ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(f.ctx, "SELECT id FROM public.deletion_jobs WHERE id=$1 FOR UPDATE", job); err != nil {
			return err
		}
		worked, err := service.ProcessCleanup(f.ctx)
		if worked {
			return errors.New("another worker acquired a locked deletion job")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	f.caseDDL(t, `ALTER TABLE public.cases ADD CONSTRAINT demo_block_erasure CHECK (private_data_erased_at IS NULL) NOT VALID`)
	if worked, err := service.ProcessCleanup(f.ctx); !worked || err == nil {
		t.Fatal("injected failure did not roll back the attempted cleanup")
	}
	assertCleanupDB(t, f, "partial erasure or missing retry", `SELECT EXISTS(SELECT 1 FROM public.deletion_jobs WHERE id=$1 AND status='failed'
		AND attempts>0 AND available_at>now() AND data_erased_at IS NULL) AND EXISTS(SELECT 1 FROM public.case_locations WHERE case_id=$2)
		AND EXISTS(SELECT 1 FROM public.reports WHERE id=$3 AND explanation='DEMO explanation')`, job, authored, report)
	f.caseDDL(t, `ALTER TABLE public.cases DROP CONSTRAINT demo_block_erasure`)
	f.exec(t, `UPDATE public.deletion_jobs SET available_at=now() WHERE id=$1`, job)
	tickCleanup(t, f, service)
	tickCleanup(t, f, service)
	assertCleanupDB(t, f, "did not erase owned private fields or retain the operator task", `SELECT
		EXISTS(SELECT 1 FROM public.cases WHERE id=$1 AND private_data_erased_at IS NOT NULL)
		AND NOT EXISTS(SELECT 1 FROM public.case_locations WHERE case_id=$1)
		AND NOT EXISTS(SELECT 1 FROM public.case_private_details WHERE case_id=$1)
		AND EXISTS(SELECT 1 FROM public.case_events WHERE case_id=$1 AND safe_payload='{}' AND actor_id IS NULL AND private_note IS NULL)
		AND EXISTS(SELECT 1 FROM public.operator_tasks WHERE case_id=$1 AND kind='account_deletion_review' AND resolved_at IS NULL)
		AND EXISTS(SELECT 1 FROM public.staff_audit_events WHERE target_id=$1 AND reason IS NULL)
		AND EXISTS(SELECT 1 FROM public.report_appeals WHERE report_id=$2 AND explanation='redacted')
		AND EXISTS(SELECT 1 FROM public.reports WHERE id=$2 AND explanation IS NULL)
		AND EXISTS(SELECT 1 FROM public.report_decisions WHERE report_id=$2 AND reason='redacted')`, authored, report)
	assertCleanupDB(t, f, "exposed deleted identity or removed an unrelated contribution", `SELECT
		EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=$1 AND status='deleted' AND email='deleted:'||id::text AND display_name IS NULL)
		AND NOT EXISTS(SELECT 1 FROM public.identity_families WHERE account_id=$1)
		AND NOT EXISTS(SELECT 1 FROM public.case_messages WHERE sender_id=$1)
		AND EXISTS(SELECT 1 FROM public.case_messages WHERE case_id=$2 AND sender_id=$3 AND plain_text='DEMO private chat')
		AND EXISTS(SELECT 1 FROM public.case_locations WHERE case_id=$2)
		AND EXISTS(SELECT 1 FROM public.deletion_jobs WHERE id=$4 AND status='processing' AND data_erased_at IS NOT NULL AND completed_at IS NULL)`, owner, other, peer, job)
	if err := store.PutImmutable(f.ctx, late, "image/jpeg", []byte("DEMO private object")); err != nil {
		t.Fatal(err)
	}
	if worked, err := mediaPG.NewWorker(db, store, media.NewVipsProcessor()).Cleanup.Next(f.ctx); err != nil || worked {
		t.Fatal("sweep ignored an unfinished write window")
	}
	f.exec(t, `UPDATE public.media_object_cleanup SET write_until=now(),delete_after=now() WHERE object_key=$1`, late)
	if worked, err := mediaPG.NewWorker(db, store, media.NewVipsProcessor()).Cleanup.Next(f.ctx); err != nil || !worked {
		t.Fatal("object sweep did not delete the late candidate")
	}
	if _, err := store.Read(f.ctx, late, 100); !errors.Is(err, objects.ErrObjectMissing) {
		t.Fatal("late private object survived physical deletion")
	}
	f.exec(t, `UPDATE public.deletion_jobs SET available_at=now() WHERE id=$1`, job)
	tickCleanup(t, f, service)
	assertCleanupDB(t, f, "completed while an unattributed legacy object still awaited cleanup", `SELECT completed_at IS NULL FROM public.deletion_jobs WHERE id=$1`, job)
	f.exec(t, `UPDATE public.media_object_cleanup SET write_until=now(),delete_after=now() WHERE object_key=$1`, legacy)
	if worked, err := mediaPG.NewWorker(db, store, media.NewVipsProcessor()).Cleanup.Next(f.ctx); err != nil || !worked {
		t.Fatal("legacy object sweep did not finish")
	}
	f.exec(t, `UPDATE public.deletion_jobs SET available_at=now() WHERE id=$1`, job)
	tickCleanup(t, f, service)
	assertCleanupDB(t, f, "job completion did not retire transient references", `SELECT EXISTS(SELECT 1 FROM public.deletion_jobs WHERE id=$1 AND status='completed'
			AND completed_at IS NOT NULL) AND NOT EXISTS(SELECT 1 FROM public.deletion_job_objects WHERE job_id=$1)`, job)
	if worked, err := service.ProcessCleanup(f.ctx); err != nil || worked {
		t.Fatal("completed work was claimed twice")
	}

	t.Run("case deletion leaves its author and their other cases active", func(t *testing.T) {
		id := cleanupCase(t, f, peer)
		photo := f.seedIntakePhoto(t, id, peer, "ready")
		// This fixture has no object files. Other tests cover the pending registry.
		f.exec(t, "DELETE FROM public.media_object_cleanup WHERE object_key IN ($1,$2,$3)", photo.source, photo.full, photo.preview)
		var item, actor pgtype.UUID
		if err := item.Scan(id); err != nil {
			t.Fatal(err)
		}
		if err := actor.Scan(peer); err != nil {
			t.Fatal(err)
		}
		err := pgx.BeginFunc(f.ctx, db, func(tx pgx.Tx) error {
			return service.Bind(tx).StartCase(f.ctx, value.ID(item), value.ID(actor))
		})
		if err != nil {
			t.Fatal(err)
		}
		assertCleanupDB(t, f, "intake did not mark ready media deleted before cleanup",
			"SELECT processing_state='deleted' AND processed_key IS NULL AND preview_key IS NULL FROM public.case_media WHERE id=$1", photo.id)
		tickCleanup(t, f, service)
		assertCleanupDB(t, f, "case deletion affected its author or unrelated case", `SELECT
			EXISTS(SELECT 1 FROM public.deletion_jobs WHERE case_id=$1 AND status='completed' AND completed_at IS NOT NULL)
			AND EXISTS(SELECT 1 FROM public.cases WHERE id=$1 AND visibility='hidden' AND private_data_erased_at IS NOT NULL)
			AND NOT EXISTS(SELECT 1 FROM public.case_private_details WHERE case_id=$1)
			AND EXISTS(SELECT 1 FROM public.operator_tasks WHERE case_id=$1 AND kind='account_deletion_review' AND resolved_at IS NULL)
			AND EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=$2 AND status='active' AND display_name='DEMO peer')
			AND EXISTS(SELECT 1 FROM public.case_private_details WHERE case_id=$3)`, id, peer, other)
	})

	t.Run("closed-case and audit retention preserve recent and open records", func(t *testing.T) {
		old, recent := cleanupCase(t, f, peer), cleanupCase(t, f, peer)
		reopening := cleanupCase(t, f, peer)
		f.exec(t, `UPDATE public.cases SET status='cancelled',cancel_reason='other',closed_at=now()-interval '93 days' WHERE id=$1`, reopening)
		tx, err := db.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(f.ctx)
		if _, err = tx.Exec(f.ctx, `UPDATE public.cases SET status='open',cancel_reason=NULL,closed_at=NULL WHERE id=$1`, reopening); err != nil {
			t.Fatal(err)
		}
		for range 16 {
			f.exec(t, `UPDATE public.cases SET status='cancelled',cancel_reason='other',closed_at=now()-interval '92 days' WHERE id=$1`, cleanupCase(t, f, peer))
		}
		f.exec(t, `UPDATE public.cases SET status='cancelled',cancel_reason='other',closed_at=now()-interval '91 days' WHERE id=$1`, old)
		f.exec(t, `UPDATE public.cases SET status='cancelled',cancel_reason='other',closed_at=now()-interval '89 days' WHERE id=$1`, recent)
		f.exec(t, `INSERT INTO public.staff_audit_events(action,target_type,target_id,created_at)
			VALUES('read_private','case',$1,now()-interval '181 days'),('read_private','case',$2,now()-interval '179 days')`, old, recent)
		if err := service.PruneRetention(f.ctx); err != nil {
			t.Fatal(err)
		}
		assertCleanupDB(t, f, "sweep did not bound the backlog by age", `SELECT
			(SELECT count(*) FROM public.cases WHERE region_id=$1 AND closed_at<=now()-interval '91 days'
			 AND private_data_erased_at IS NOT NULL)=16 AND EXISTS(SELECT 1 FROM public.case_locations WHERE case_id=$2)`, f.regionID, old)
		if err := tx.Commit(f.ctx); err != nil {
			t.Fatal(err)
		}
		if err := service.PruneRetention(f.ctx); err != nil {
			t.Fatal(err)
		}
		assertCleanupDB(t, f, "concurrent reopen lost private data", `SELECT EXISTS(SELECT 1 FROM public.case_locations WHERE case_id=$1)`, reopening)
		assertCleanupDB(t, f, "retention cutoff violated", `SELECT EXISTS(SELECT 1 FROM public.cases WHERE id=$1 AND private_data_erased_at IS NOT NULL)
			AND NOT EXISTS(SELECT 1 FROM public.case_locations WHERE case_id=$1)
			AND NOT EXISTS(SELECT 1 FROM public.staff_audit_events WHERE target_id=$1)
			AND EXISTS(SELECT 1 FROM public.staff_audit_events WHERE target_id=$2)
			AND (SELECT count(*) FROM public.case_locations WHERE case_id IN ($2,$3))=2`, old, recent, other)
	})
	t.Run("account sender outbox deletion rolls back inside cleanup savepoint", func(t *testing.T) {
		f.testSenderOutboxRollback(t, service, peer)
	})
	batchPeer := newID(t)
	f.exec(t, "INSERT INTO public.identity_accounts(id,email,locale) VALUES($1,$2,'en')", batchPeer, demoEmail(t))
	t.Run("case observation deletion rolls back inside cleanup savepoint", func(t *testing.T) {
		f.testObservationBatchRollback(t, service, peer, batchPeer, false)
	})
	t.Run("case observation deletion rolls back in ordinary retention transaction", func(t *testing.T) {
		f.testObservationBatchRollback(t, service, peer, batchPeer, true)
	})
}

func cleanupCase(t *testing.T, f caseTestFixture, actor string) string {
	t.Helper()
	id := newID(t)
	f.exec(t, `INSERT INTO public.cases(id,author_id,client_request_id,create_digest,ugc_rules_version,region_id,animal_type,situation,
		observations,urgency,visibility,observed_at,created_at,updated_at)
		VALUES($1,$2,gen_random_uuid(),decode(repeat('01',32),'hex'),'DEMO',$3,'dog','other','{}','standard','listed',now(),now(),now())`, id, actor, f.regionID)
	f.exec(t, `INSERT INTO public.case_locations(case_id,exact_position,source,updated_at)
		VALUES($1,ST_SetSRID(ST_MakePoint(0.5,0.5),4326),'manual',now())`, id)
	f.exec(t, `INSERT INTO public.case_private_details(case_id,description,reporter_is_nearby) VALUES($1,'DEMO private details',true)`, id)
	return id
}

func tickCleanup(t *testing.T, f caseTestFixture, service *deletion.Service) {
	t.Helper()
	if worked, err := service.ProcessCleanup(f.ctx); err != nil || !worked {
		t.Fatalf("cleanup worker did not advance the fixture: %v", err)
	}
}

func assertCleanupDB(t *testing.T, f caseTestFixture, message, query string, args ...any) {
	t.Helper()
	var ok bool
	if err := f.db.QueryRow(f.ctx, query, args...).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal(message)
	}
}
