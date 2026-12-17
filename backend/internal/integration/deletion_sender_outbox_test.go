package integration

import (
	"errors"
	"fmt"
	"testing"
	"time"

	deletion "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type senderOutboxReference struct {
	event, job, message string
}

func (f caseTestFixture) seedSenderOutbox(t *testing.T, incident, assignment, sender string, sequence int) senderOutboxReference {
	t.Helper()
	r := senderOutboxReference{event: newID(t), job: newID(t), message: newID(t)}
	f.exec(t, `INSERT INTO public.case_events(id,case_id,sequence,type,actor_id,visibility_class,safe_payload,private_note,created_at)
		VALUES($1,$2,$3,'message_sent',$4,'staff','{"demo":true}','DEMO message event',clock_timestamp())`, r.event, incident, sequence, sender)
	f.exec(t, `INSERT INTO public.case_messages(id,case_id,assignment_id,event_id,sender_id,client_message_id,command_digest,plain_text,sent_at)
		VALUES($1,$2,$3,$4,$5,gen_random_uuid(),decode(repeat('00',32),'hex'),'DEMO chat',clock_timestamp())`,
		r.message, incident, assignment, r.event, sender)
	f.exec(t, `INSERT INTO public.outbox_jobs(id,event_id,kind,dedup_key,available_at)
		VALUES($1,$2,'case_message',$3,clock_timestamp())`, r.job, r.event, "demo-sender-erase:"+r.event)
	return r
}

func (r senderOutboxReference) snapshot(t *testing.T, f caseTestFixture) string {
	t.Helper()
	return (caseMessageFixture{caseTestFixture: f}).erasurePushSnapshot(t, `SELECT jsonb_build_array(
		(SELECT jsonb_build_array(to_jsonb(e),e.xmin::text) FROM public.case_events e WHERE id=$1),
		(SELECT jsonb_build_array(to_jsonb(j),j.xmin::text) FROM public.outbox_jobs j WHERE id=$2),
		(SELECT jsonb_build_array(to_jsonb(m),m.xmin::text) FROM public.case_messages m WHERE id=$3))::text`,
		r.event, r.job, r.message)
}

func (f caseTestFixture) testSenderOutboxRollback(t *testing.T, service *deletion.Service, peer string) {
	t.Helper()
	sender, assignment, inbox, report, audit := newID(t), newID(t), newID(t), newID(t), newID(t)
	incident := cleanupCase(t, f, peer)
	f.exec(t, "INSERT INTO public.identity_accounts(id,email,locale) VALUES($1,$2,'en')", sender, demoEmail(t))
	f.exec(t, `INSERT INTO public.case_assignments(id,case_id,responder_id,started_at,ended_at,end_reason)
		VALUES($1,$2,$3,now()-interval '2 days',now()-interval '1 day','DEMO end reason')`, assignment, incident, sender)
	target, other := f.seedSenderOutbox(t, incident, assignment, sender, 1), f.seedSenderOutbox(t, incident, assignment, peer, 2)
	nonMessageEvent, nonMessageJob := newID(t), newID(t)
	f.exec(t, `INSERT INTO public.case_events(id,case_id,sequence,type,actor_id,visibility_class,created_at)
		VALUES($1,$2,3,'created',$3,'staff',clock_timestamp())`, nonMessageEvent, incident, sender)
	f.exec(t, `INSERT INTO public.outbox_jobs(id,event_id,kind,dedup_key,available_at)
		VALUES($1,$2,'evaluate_case_dispatch',$3,clock_timestamp())`, nonMessageJob, nonMessageEvent, "demo-non-message:"+nonMessageEvent)
	f.exec(t, `INSERT INTO public.in_app_notifications(id,event_id,case_id,recipient_id,assignment_id,type)
		VALUES($1,$2,$3,$4,$5,'case_message_received')`, inbox, target.event, incident, peer, assignment)
	f.exec(t, `INSERT INTO public.reports(id,reporter_id,region_id,case_id,target_type,target_id,category,explanation)
		VALUES($1,$2,$3,$4,'message',$5,'other','DEMO report')`, report, peer, f.regionID, incident, target.message)
	f.exec(t, `INSERT INTO public.staff_audit_events(id,action,target_type,target_id,reason)
		VALUES($1,'read_private','message',$2,'DEMO audit')`, audit, target.message)
	if err := pgx.BeginFunc(f.ctx, f.db, func(tx pgx.Tx) error {
		_, err := service.Bind(tx).StartAccount(f.ctx, value.ParseID(sender))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var job string
	if err := f.db.QueryRow(f.ctx, "SELECT id FROM public.deletion_jobs WHERE account_id=$1", sender).Scan(&job); err != nil {
		t.Fatal(err)
	}
	targetBefore, peerBefore := target.snapshot(t, f), other.snapshot(t, f)
	read := caseMessageFixture{caseTestFixture: f}
	nonMessageBefore := read.erasurePushSnapshot(t, "SELECT jsonb_build_array(to_jsonb(j),j.xmin::text)::text FROM public.outbox_jobs j WHERE id=$1", nonMessageJob)
	state := func() string {
		return read.erasurePushSnapshot(t, `SELECT jsonb_build_array(
			(SELECT jsonb_build_array(to_jsonb(c),c.xmin::text) FROM public.cases c WHERE id=$1),
			(SELECT jsonb_build_array(to_jsonb(a),a.xmin::text) FROM public.identity_accounts a WHERE id=$2),
			(SELECT jsonb_build_array(to_jsonb(n),n.xmin::text) FROM public.in_app_notifications n WHERE id=$3),
			(SELECT jsonb_build_array(to_jsonb(r),r.xmin::text) FROM public.reports r WHERE id=$4),
			(SELECT jsonb_build_array(to_jsonb(a),a.xmin::text) FROM public.staff_audit_events a WHERE id=$5))::text`,
			incident, sender, inbox, report, audit)
	}
	stateBefore := state()
	assertCleanupDB(t, f, "intake did not leave the targeted physical rows for Cleanup", `SELECT
		EXISTS(SELECT 1 FROM public.outbox_jobs WHERE id=$1 AND event_id=$2)
		AND EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id=$3)
		AND EXISTS(SELECT 1 FROM public.reports WHERE id=$4 AND explanation IS NOT NULL)
		AND EXISTS(SELECT 1 FROM public.staff_audit_events WHERE id=$5 AND reason IS NOT NULL)`, target.job, target.event, inbox, report, audit)
	remove := f.failAfterSenderOutbox(t, incident, target, other, nonMessageJob, inbox, report, audit)
	var started time.Time
	if err := f.db.QueryRow(f.ctx, "SELECT clock_timestamp()").Scan(&started); err != nil {
		t.Fatal(err)
	}
	worked, err := service.ProcessCleanup(f.ctx)
	var fault *pgconn.PgError
	if !worked || !errors.As(err, &fault) || fault.Code != "P1141" {
		t.Fatalf("expected exact post-outbox witness: worked=%t, %v", worked, err)
	}
	assertCleanupDB(t, f, "expected one physical slot-four fault", "SELECT last_value=1 AND is_called FROM public.demo_sender_outbox_witness")
	if target.snapshot(t, f) != targetBefore || other.snapshot(t, f) != peerBefore || state() != stateBefore {
		t.Fatal("late failure changed captured physical tuples or tuple versions")
	}
	assertCleanupDB(t, f, "outer retry state changed", `SELECT status='failed' AND attempts=1
		AND data_erased_at IS NULL AND completed_at IS NULL AND available_at >= $2::timestamptz+interval '5 seconds'
		AND available_at<=clock_timestamp()+interval '5 seconds' FROM public.deletion_jobs WHERE id=$1`, job, started)
	remove()
	f.exec(t, "UPDATE public.deletion_jobs SET available_at=clock_timestamp() WHERE id=$1", job)
	tickCleanup(t, f, service)
	if other.snapshot(t, f) != peerBefore ||
		read.erasurePushSnapshot(t, "SELECT jsonb_build_array(to_jsonb(j),j.xmin::text)::text FROM public.outbox_jobs j WHERE id=$1", nonMessageJob) != nonMessageBefore {
		t.Fatal("cleanup touched another sender or a non-message job")
	}
	assertCleanupDB(t, f, "sender-scoped deletion did not retain the redacted event and third-party case", `SELECT
		NOT EXISTS(SELECT 1 FROM public.outbox_jobs WHERE id=$1)
		AND NOT EXISTS(SELECT 1 FROM public.case_messages WHERE id=$2)
		AND EXISTS(SELECT 1 FROM public.case_events WHERE id=$3 AND case_id=$4 AND actor_id IS NULL AND safe_payload='{}' AND private_note IS NULL)
		AND EXISTS(SELECT 1 FROM public.cases WHERE id=$4 AND author_id=$5 AND visibility='listed' AND deletion_requested_at IS NULL AND chat_moderation_revision=2)
		AND EXISTS(SELECT 1 FROM public.case_private_details WHERE case_id=$4)
		AND EXISTS(SELECT 1 FROM public.identity_accounts WHERE id=$6 AND status='deleted')
		AND EXISTS(SELECT 1 FROM public.deletion_jobs WHERE id=$7 AND status='completed' AND attempts=1)`,
		target.job, target.message, target.event, incident, peer, sender, job)
	t.Log("account cleanup retained one retry and removed only the departing sender's message job")
}

func (f caseTestFixture) failAfterSenderOutbox(t *testing.T, incident string, target, other senderOutboxReference, nonMessageJob, inbox, report, audit string) func() {
	t.Helper()
	f.caseDDL(t, "CREATE SEQUENCE public.demo_sender_outbox_witness")
	t.Cleanup(func() { f.caseDDL(t, "DROP SEQUENCE public.demo_sender_outbox_witness") })
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_sender_outbox_witness() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF OLD.id='%s' THEN
			IF current_setting('lock_timeout')<>'2s' OR current_setting('statement_timeout')<>'5s'
				OR pg_current_xact_id_if_assigned() IS NULL OR NEW.chat_moderation_revision<>OLD.chat_moderation_revision+1
				OR EXISTS(SELECT 1 FROM public.outbox_jobs WHERE id='%s')
				OR (SELECT count(*) FROM public.outbox_jobs WHERE id IN ('%s','%s'))<>2
				OR EXISTS(SELECT 1 FROM public.in_app_notifications WHERE id='%s')
				OR NOT EXISTS(SELECT 1 FROM public.reports WHERE id='%s' AND explanation IS NULL)
				OR NOT EXISTS(SELECT 1 FROM public.staff_audit_events WHERE id='%s' AND reason IS NULL)
				OR NOT EXISTS(SELECT 1 FROM public.case_messages WHERE id='%s' AND event_id='%s')
				OR NOT EXISTS(SELECT 1 FROM public.case_events WHERE id='%s' AND actor_id IS NOT NULL)
			THEN RAISE EXCEPTION USING ERRCODE='P1140',MESSAGE='DEMO unexpected account cleanup batch state'; END IF;
			PERFORM nextval('public.demo_sender_outbox_witness');
			RAISE EXCEPTION USING ERRCODE='P1141',MESSAGE='DEMO next statement failed after sender outbox removal';
		END IF;
		RETURN NEW;
	END
	$$`, incident, target.job, other.job, nonMessageJob, inbox, report, audit, target.message, target.event, target.event))
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_sender_outbox_witness()") })
	f.caseDDL(t, `CREATE TRIGGER demo_sender_outbox_witness BEFORE UPDATE OF chat_moderation_revision ON public.cases
		FOR EACH ROW EXECUTE FUNCTION public.demo_sender_outbox_witness()`)
	remove := func() { f.caseDDL(t, "DROP TRIGGER IF EXISTS demo_sender_outbox_witness ON public.cases") }
	t.Cleanup(remove)
	return remove
}
