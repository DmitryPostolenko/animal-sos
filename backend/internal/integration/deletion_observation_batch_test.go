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

type observationBatchCase struct {
	id, event, outbox, audit, report, reportAudit string
}

func (f caseTestFixture) seedObservationBatchCase(t *testing.T, owner, follower string) observationBatchCase {
	t.Helper()
	p := observationBatchCase{id: cleanupCase(t, f, owner), event: newID(t), outbox: newID(t), audit: newID(t), report: newID(t), reportAudit: newID(t)}
	f.exec(t, `INSERT INTO public.case_events(id,case_id,sequence,type,actor_id,visibility_class,safe_payload,private_note,created_at)
		VALUES($1,$2,1,'created',$3,'staff','{"legacy":"DEMO"}','DEMO retained private note',clock_timestamp())`, p.event, p.id, owner)
	f.exec(t, `INSERT INTO public.outbox_jobs(id,event_id,kind,dedup_key,available_at)
		VALUES($1,$2,'evaluate_case_dispatch',$3,clock_timestamp())`, p.outbox, p.event, "demo-observation-batch:"+p.event)
	f.exec(t, `INSERT INTO public.case_response_observations(case_id,dispatch_generation,response_state,due_at)
		SELECT id,dispatch_generation,'waiting_for_acceptance',clock_timestamp()+interval '20 minutes' FROM public.cases WHERE id=$1`, p.id)
	f.exec(t, `INSERT INTO public.operator_tasks(region_id,case_id,kind,dispatch_generation,due_at)
		SELECT region_id,id,'no_response',dispatch_generation,clock_timestamp() FROM public.cases WHERE id=$1`, p.id)
	f.exec(t, `INSERT INTO public.case_follows(case_id,user_id,source,created_at)
		VALUES($1,$2,'direct',clock_timestamp())`, p.id, follower)
	f.exec(t, `INSERT INTO public.in_app_notifications(event_id,case_id,recipient_id,type)
		VALUES($1,$2,$3,'case_status_changed')`, p.event, p.id, follower)
	f.exec(t, `INSERT INTO public.reports(id,reporter_id,region_id,case_id,target_type,target_id,category,explanation)
		VALUES($1,$2,$3,$4,'case',$4,'other','DEMO private report')`, p.report, follower, f.regionID, p.id)
	f.exec(t, `INSERT INTO public.staff_audit_events(id,action,target_type,target_id,reason)
		VALUES($1,'requeue','job',$2,'DEMO original job audit'),($3,'read_private','report',$4,'DEMO original report audit')`, p.audit, p.outbox, p.reportAudit, p.report)
	return p
}

func (p observationBatchCase) snapshot(t *testing.T, f caseTestFixture) string {
	t.Helper()
	return (caseMessageFixture{caseTestFixture: f}).erasurePushSnapshot(t, `SELECT jsonb_build_array(
		(SELECT jsonb_build_array(to_jsonb(c),c.xmin::text) FROM public.cases c WHERE id=$1),
		(SELECT jsonb_build_array(to_jsonb(o),o.xmin::text) FROM public.case_response_observations o WHERE case_id=$1),
		(SELECT jsonb_build_array(to_jsonb(j),j.xmin::text) FROM public.outbox_jobs j WHERE id=$2),
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(a),a.xmin::text) ORDER BY id) FROM public.staff_audit_events a WHERE id IN ($3,$4)),
		(SELECT jsonb_build_array(to_jsonb(r),r.xmin::text) FROM public.reports r WHERE id=$5),
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(t),t.xmin::text) ORDER BY id) FROM public.operator_tasks t WHERE case_id=$1),
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(e),e.xmin::text) ORDER BY id) FROM public.case_events e WHERE case_id=$1),
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(n),n.xmin::text) ORDER BY id) FROM public.in_app_notifications n WHERE case_id=$1),
		(SELECT jsonb_agg(jsonb_build_array(to_jsonb(x),x.xmin::text) ORDER BY user_id) FROM public.case_follows x WHERE case_id=$1),
		(SELECT jsonb_build_array(to_jsonb(d),d.xmin::text) FROM public.case_private_details d WHERE case_id=$1)
		)::text`, p.id, p.outbox, p.audit, p.reportAudit, p.report)
}

// Observe the adjacent statements independently; the sequence survives the failed batch.
func (p observationBatchCase) witnessOutboxOrdinal(t *testing.T, f caseTestFixture) func() {
	t.Helper()
	f.caseDDL(t, "CREATE SEQUENCE public.demo_erasure_outbox_witness")
	t.Cleanup(func() { f.caseDDL(t, "DROP SEQUENCE public.demo_erasure_outbox_witness") })
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_erasure_outbox_witness() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF TG_TABLE_NAME='outbox_jobs' THEN
			IF OLD.id<>'%[1]s' THEN RETURN OLD; END IF;
		ELSE
			IF OLD.case_id<>'%[2]s' THEN RETURN OLD; END IF;
		END IF;
		IF NOT (SELECT count(*)=2 AND bool_and(reason IS NULL) FROM public.staff_audit_events WHERE id IN ('%[3]s','%[4]s'))
			OR NOT EXISTS(SELECT 1 FROM public.reports WHERE id='%[5]s' AND explanation IS NULL)
			OR NOT EXISTS(SELECT 1 FROM public.case_events WHERE id='%[6]s' AND private_note='DEMO retained private note')
			OR NOT EXISTS(SELECT 1 FROM public.case_response_observations WHERE case_id='%[2]s')
			OR NOT EXISTS(SELECT 1 FROM public.case_follows WHERE case_id='%[2]s')
			OR NOT EXISTS(SELECT 1 FROM public.in_app_notifications WHERE case_id='%[2]s')
		THEN RAISE EXCEPTION USING ERRCODE='P1130',MESSAGE='DEMO unexpected outbox boundary state'; END IF;
		IF TG_TABLE_NAME='outbox_jobs' THEN
			IF NOT EXISTS(SELECT 1 FROM public.outbox_jobs WHERE id='%[1]s' AND event_id='%[6]s')
				OR nextval('public.demo_erasure_outbox_witness')<>1
			THEN RAISE EXCEPTION USING ERRCODE='P1131',MESSAGE='DEMO outbox statement not first after audit'; END IF;
		ELSE
			IF EXISTS(SELECT 1 FROM public.outbox_jobs WHERE id='%[1]s')
				OR nextval('public.demo_erasure_outbox_witness')<>2
			THEN RAISE EXCEPTION USING ERRCODE='P1132',MESSAGE='DEMO inbox statement not after outbox'; END IF;
		END IF;
		RETURN OLD;
	END
	$$`, p.outbox, p.id, p.audit, p.reportAudit, p.report, p.event))
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_erasure_outbox_witness()") })
	for _, table := range []string{"outbox_jobs", "in_app_notifications"} {
		f.caseDDL(t, "CREATE TRIGGER demo_erasure_outbox_witness BEFORE DELETE ON public."+table+
			" FOR EACH ROW EXECUTE FUNCTION public.demo_erasure_outbox_witness()")
	}
	remove := func() {
		for _, table := range []string{"outbox_jobs", "in_app_notifications"} {
			f.caseDDL(t, "DROP TRIGGER IF EXISTS demo_erasure_outbox_witness ON public."+table)
		}
	}
	t.Cleanup(remove)
	return remove
}

func (p observationBatchCase) failFirstStatementAfterDelete(t *testing.T, f caseTestFixture, lockTimeout, statementTimeout string) func() {
	t.Helper()
	f.caseDDL(t, "CREATE SEQUENCE public.demo_erasure_observation_witness")
	t.Cleanup(func() { f.caseDDL(t, "DROP SEQUENCE public.demo_erasure_observation_witness") })
	f.caseDDL(t, fmt.Sprintf(`CREATE FUNCTION public.demo_erasure_observation_witness() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF OLD.case_id='%s' THEN
			IF current_setting('lock_timeout')<>'%s' OR current_setting('statement_timeout')<>'%s'
				OR pg_current_xact_id_if_assigned() IS NULL
				OR EXISTS(SELECT 1 FROM public.case_response_observations WHERE case_id=OLD.case_id)
				OR EXISTS(SELECT 1 FROM public.outbox_jobs WHERE id='%s')
				OR EXISTS(SELECT 1 FROM public.in_app_notifications WHERE case_id=OLD.case_id)
				OR NOT (SELECT count(*)=2 AND bool_and(reason IS NULL) FROM public.staff_audit_events WHERE id IN ('%s','%s'))
				OR NOT EXISTS(SELECT 1 FROM public.reports WHERE id='%s' AND explanation IS NULL)
				OR NOT EXISTS(SELECT 1 FROM public.case_events WHERE id='%s' AND private_note='DEMO retained private note' AND actor_id IS NOT NULL)
				OR NOT EXISTS(SELECT 1 FROM public.case_private_details WHERE case_id=OLD.case_id)
				OR NOT EXISTS(SELECT 1 FROM public.cases WHERE id=OLD.case_id AND private_data_erased_at IS NULL)
				OR NOT EXISTS(SELECT 1 FROM public.operator_tasks WHERE case_id=OLD.case_id AND kind='no_response')
			THEN RAISE EXCEPTION USING ERRCODE='P1110',MESSAGE='DEMO unexpected case-erasure batch state'; END IF;
			PERFORM nextval('public.demo_erasure_observation_witness');
			RAISE EXCEPTION USING ERRCODE='P1111',MESSAGE='DEMO next batch statement failed after observation removal';
		END IF;
		RETURN OLD;
	END
	$$`, p.id, lockTimeout, statementTimeout, p.outbox, p.audit, p.reportAudit, p.report, p.event))
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_erasure_observation_witness()") })
	f.caseDDL(t, `CREATE TRIGGER demo_erasure_observation_witness BEFORE DELETE ON public.case_follows
		FOR EACH ROW EXECUTE FUNCTION public.demo_erasure_observation_witness()`)
	remove := func() { f.caseDDL(t, "DROP TRIGGER IF EXISTS demo_erasure_observation_witness ON public.case_follows") }
	t.Cleanup(remove)
	return remove
}

func (f caseTestFixture) testObservationBatchRollback(t *testing.T, service *deletion.Service, owner, peer string, prune bool) {
	t.Helper()
	p, control := f.seedObservationBatchCase(t, owner, peer), f.seedObservationBatchCase(t, peer, owner)
	var job string
	var run func() error
	lockTimeout, statementTimeout := "2s", "5s"
	if prune {
		f.exec(t, "UPDATE public.cases SET status='cancelled',cancel_reason='other',closed_at=now()-interval '91 days' WHERE id=$1", p.id)
		run = func() error { return service.PruneRetention(f.ctx) }
		if err := f.db.QueryRow(f.ctx, "SELECT current_setting('lock_timeout'),current_setting('statement_timeout')").
			Scan(&lockTimeout, &statementTimeout); err != nil {
			t.Fatal("could not read baseline retention transaction timeouts")
		}
	} else {
		if err := pgx.BeginFunc(f.ctx, f.db, func(tx pgx.Tx) error {
			return service.Bind(tx).StartCase(f.ctx, value.ParseID(p.id), value.ParseID(owner))
		}); err != nil {
			t.Fatal(err)
		}
		// Intake purges existing inbox rows. Add a disposable retained row so
		// the adjacent batch statement remains observable in this cohort.
		f.exec(t, `INSERT INTO public.in_app_notifications(event_id,case_id,recipient_id,type)
			VALUES($1,$2,$3,'case_status_changed')`, p.event, p.id, peer)
		if err := f.db.QueryRow(f.ctx, "SELECT id FROM public.deletion_jobs WHERE case_id=$1", p.id).Scan(&job); err != nil {
			t.Fatal("could not read the legitimate cleanup job")
		}
		run = func() error {
			worked, err := service.ProcessCleanup(f.ctx)
			if !worked {
				t.Fatal("original cleanup worker did not select the case job")
			}
			return err
		}
	}
	original, unchanged := p.snapshot(t, f), control.snapshot(t, f)
	removeOutboxWitness := p.witnessOutboxOrdinal(t, f)
	remove := p.failFirstStatementAfterDelete(t, f, lockTimeout, statementTimeout)
	var started time.Time
	if err := f.db.QueryRow(f.ctx, "SELECT clock_timestamp()").Scan(&started); err != nil {
		t.Fatal("could not anchor the cleanup retry")
	}
	var fault *pgconn.PgError
	if err := run(); !errors.As(err, &fault) || fault.Code != "P1111" {
		t.Fatalf("expected precisely the witnessed late SQLSTATE: %v", err)
	}
	assertCleanupDB(t, f, "expected exactly one after-delete witness", "SELECT last_value=1 AND is_called FROM public.demo_erasure_observation_witness")
	assertCleanupDB(t, f, "expected ordered outbox and inbox witnesses", "SELECT last_value=2 AND is_called FROM public.demo_erasure_outbox_witness")
	if p.snapshot(t, f) != original || control.snapshot(t, f) != unchanged {
		t.Fatal("late failure did not restore the original physical audit, observation, jobs or case rows")
	}
	if prune {
		assertCleanupDB(t, f, "retention incorrectly left an intake job", "SELECT NOT EXISTS(SELECT 1 FROM public.deletion_jobs WHERE case_id=$1)", p.id)
	} else {
		assertCleanupDB(t, f, "cleanup did not retain only the expected durable retry",
			`SELECT status='failed' AND attempts=1 AND data_erased_at IS NULL AND completed_at IS NULL
			AND available_at >= $2::timestamptz + interval '5 seconds' AND available_at <= clock_timestamp()+interval '5 seconds'
			FROM public.deletion_jobs WHERE id=$1`, job, started)
		f.exec(t, "UPDATE public.deletion_jobs SET available_at=clock_timestamp() WHERE id=$1", job)
	}
	remove()
	removeOutboxWitness()
	if err := run(); err != nil {
		t.Fatal(err)
	}
	assertCleanupDB(t, f, "retry did not retain the redacted case/event skeleton and remove observation/follow/outbox",
		`SELECT EXISTS(SELECT 1 FROM public.cases WHERE id=$1 AND private_data_erased_at IS NOT NULL AND chat_moderation_revision=1)
		AND EXISTS(SELECT 1 FROM public.case_events WHERE id=$2 AND case_id=$1 AND private_note IS NULL AND actor_id IS NULL AND safe_payload='{}')
		AND NOT EXISTS(SELECT 1 FROM public.outbox_jobs WHERE id=$3)
		AND NOT EXISTS(SELECT 1 FROM public.case_response_observations WHERE case_id=$1)
		AND NOT EXISTS(SELECT 1 FROM public.case_follows WHERE case_id=$1)
		AND NOT EXISTS(SELECT 1 FROM public.case_private_details WHERE case_id=$1)
		AND (SELECT count(*)=2 AND bool_and(reason IS NULL) FROM public.staff_audit_events WHERE id IN ($4,$5))
		AND EXISTS(SELECT 1 FROM public.operator_tasks WHERE case_id=$1 AND kind='no_response')`, p.id, p.event, p.outbox, p.audit, p.reportAudit)
	if control.snapshot(t, f) != unchanged {
		t.Fatal("retry rewrote unrelated case rows")
	}
	if prune {
		assertCleanupDB(t, f, "retention retry created an intake job", "SELECT NOT EXISTS(SELECT 1 FROM public.deletion_jobs WHERE case_id=$1)", p.id)
		t.Log("retention transaction rolled back the physical batch and retried without creating an intake job")
	} else {
		assertCleanupDB(t, f, "successful retry lost the original single failed attempt",
			"SELECT status='completed' AND attempts=1 AND data_erased_at IS NOT NULL AND completed_at IS NOT NULL FROM public.deletion_jobs WHERE id=$1", job)
		t.Log("cleanup savepoint rolled back the physical batch while outer transaction retained one failed attempt")
	}
}
