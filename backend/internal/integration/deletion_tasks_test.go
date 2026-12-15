package integration

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func (f caseTestFixture) testDeletionReviewTaskGuards(t *testing.T, request func(caseID, key string, version int) response) {
	t.Helper()
	newCase := func(t *testing.T) (string, string) {
		t.Helper()
		reporter, access := f.reporter(t)
		body := f.publication(t)
		item := f.assertPublished(t, f.createCase(body, access, newID(t)), reporter, body)
		return item.ID, access
	}
	t.Run("closed intake creates no review task", func(t *testing.T) {
		id, access := newCase(t)
		f.assignmentCommand("/cases/"+id+"/cancel", map[string]string{"cancel_reason": "mistake"}, access, newID(t), 1).want(t, http.StatusOK)
		f.witnessErasureReviewInsert(t, id)
		request(id, newID(t), 2).want(t, http.StatusNoContent)
		assertCleanupDB(t, f, "closed case was not erased or attempted to insert a review",
			`SELECT NOT (SELECT is_called FROM public.demo_erasure_review_insert)
				AND NOT EXISTS(SELECT 1 FROM public.operator_tasks WHERE case_id=$1 AND kind='account_deletion_review')
				AND EXISTS(SELECT 1 FROM public.cases WHERE id=$1 AND closed_at IS NOT NULL AND deletion_requested_at IS NOT NULL)
				AND EXISTS(SELECT 1 FROM public.deletion_jobs WHERE case_id=$1)`, id)
	})

	t.Run("open intake deduplicates the existing review task", func(t *testing.T) {
		id, _ := newCase(t)
		existing := newID(t)
		f.exec(t, `INSERT INTO public.operator_tasks(id,region_id,case_id,kind,dispatch_generation,due_at)
			SELECT $2,region_id,id,'account_deletion_review',dispatch_generation,TIMESTAMPTZ '2001-01-01 00:00:00+00'
			FROM public.cases WHERE id=$1 AND status='open' AND closed_at IS NULL`, id, existing)
		var generation int
		if err := f.db.QueryRow(f.ctx, `SELECT dispatch_generation FROM public.operator_tasks
			WHERE id=$1 AND resolved_at IS NULL`, existing).Scan(&generation); err != nil {
			t.Fatal("could not establish the open same-generation review")
		}
		f.witnessErasureReviewInsert(t, id)
		key := newID(t)
		request(id, key, 1).want(t, http.StatusNoContent)
		assertCleanupDB(t, f, "fresh open-case request did not attempt and deduplicate the same-generation review",
			`SELECT (SELECT last_value=1 AND is_called FROM public.demo_erasure_review_insert)
				AND (SELECT count(*)=1 AND bool_and(t.id=$2 AND t.dispatch_generation=$3
					AND c.dispatch_generation=$3 AND t.region_id=c.region_id AND t.activity_version=0
					AND t.due_at=TIMESTAMPTZ '2001-01-01 00:00:00+00' AND t.resolved_at IS NOT NULL)
					FROM public.operator_tasks t JOIN public.cases c ON c.id=t.case_id
					WHERE t.case_id=$1 AND t.kind='account_deletion_review')
				AND (SELECT count(*)=1 FROM public.deletion_jobs WHERE case_id=$1)`, id, existing, generation)
		resolveTime := func() time.Time {
			t.Helper()
			var at time.Time
			if err := f.db.QueryRow(f.ctx, "SELECT resolved_at FROM public.operator_tasks WHERE id=$1", existing).Scan(&at); err != nil {
				t.Fatal("duplicate or replay reopened the original review or lost its identity")
			}
			return at
		}
		resolved := resolveTime()
		request(id, key, 1).want(t, http.StatusNoContent)
		if !resolveTime().Equal(resolved) {
			t.Fatal("request replay changed the original task resolution")
		}
		assertCleanupDB(t, f, "request replay attempted a second review insert",
			"SELECT last_value=1 AND is_called FROM public.demo_erasure_review_insert")
	})
	t.Run("capped case intake retains the earlier mark", func(t *testing.T) { f.testErasureMaxVersion(t, request) })
}

func (f caseTestFixture) witnessErasureReviewInsert(t *testing.T, id string) {
	t.Helper()
	f.caseDDL(t, "CREATE SEQUENCE public.demo_erasure_review_insert")
	t.Cleanup(func() { f.caseDDL(t, "DROP SEQUENCE public.demo_erasure_review_insert") })
	f.caseDDL(t, `CREATE FUNCTION public.demo_witness_erasure_review_insert() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			PERFORM nextval('public.demo_erasure_review_insert');
			RETURN NEW;
		END;
		$$`)
	t.Cleanup(func() { f.caseDDL(t, "DROP FUNCTION public.demo_witness_erasure_review_insert()") })
	// BEFORE INSERT runs even when the unique key later produces DO NOTHING.
	f.caseDDL(t, fmt.Sprintf(`CREATE TRIGGER demo_witness_erasure_review_insert BEFORE INSERT ON public.operator_tasks
		FOR EACH ROW WHEN (NEW.kind='account_deletion_review' AND NEW.case_id='%s')
		EXECUTE FUNCTION public.demo_witness_erasure_review_insert()`, id))
	t.Cleanup(func() { f.caseDDL(t, "DROP TRIGGER demo_witness_erasure_review_insert ON public.operator_tasks") })
}
