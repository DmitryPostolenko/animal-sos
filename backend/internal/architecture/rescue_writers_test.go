package architecture

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestRescueSQLMutationTargets(t *testing.T) {
	tests := []struct {
		name, query string
		want        []sqlWrite
	}{
		{"nested writable CTEs", `WITH first AS (WITH gone AS (
			DELETE FROM ONLY "public"."outbox_jobs" WHERE id=$1 RETURNING id)
			SELECT * FROM gone), second AS (UPDATE operator_tasks AS t
			SET resolved_at=clock_timestamp() WHERE t.id=$1 RETURNING id)
			INSERT INTO public.case_response_observations (case_id) SELECT id FROM second`,
			[]sqlWrite{{"outbox_jobs", "DELETE"}, {"operator_tasks", "UPDATE"}, {"case_response_observations", "INSERT"}}},
		{"read with row lock", `WITH x AS (SELECT * FROM public.outbox_jobs FOR UPDATE)
			SELECT * FROM public.operator_tasks FOR UPDATE OF operator_tasks`, nil},
		{"SQL-looking literals", `SELECT 'UPDATE public.outbox_jobs SET x=1',
			E'don\'t DELETE FROM operator_tasks', $q$INSERT INTO public.case_response_observations$q$,
			"UPDATE" FROM "operator_tasks" -- DELETE FROM public.operator_tasks
			/* a /* INSERT INTO public.outbox_jobs */ UPDATE operator_tasks SET x=3 */`, nil},
		{"similar names or another schema", `UPDATE other.outbox_jobs SET x=1;
			DELETE FROM public.outbox_jobs_archive; INSERT INTO "OUTBOX_JOBS" (id) VALUES ($1);
			UPDATE "outbox_jobs""" SET x=2`, nil},
		{"comments between significant tokens", `UPDATE /* audit */ public . "outbox_jobs" j SET status='failed'`,
			[]sqlWrite{{"outbox_jobs", "UPDATE"}}},
		{"upsert counts its target once", `INSERT INTO public.case_response_observations (case_id) VALUES ($1)
			ON CONFLICT (case_id) DO UPDATE SET due_at=$2`, []sqlWrite{{"case_response_observations", "INSERT"}}},
		{"update-only target and alias", `UPDATE ONLY public.operator_tasks* t SET resolved_at=$1`,
			[]sqlWrite{{"operator_tasks", "UPDATE"}}},
		{"not SQL", `log mentions DELETE FROM public.outbox_jobs`, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			writes, _ := rescueSQL(tc.query)
			if !slices.Equal(writes, tc.want) {
				t.Fatalf("got %v, want %v", writes, tc.want)
			}
		})
	}
}

func TestRescueSQLFingerprint(t *testing.T) {
	query := "WITH c AS (UPDATE public.operator_tasks SET due_at=$1 RETURNING id) SELECT 'a  b' FROM c"
	_, hash := rescueSQL(query)
	_, same := rescueSQL("with c AS (update public /* debt */ . operator_tasks SET due_at = $1 RETURNING id)\nSELECT 'a  b' FROM c")
	_, changedOuter := rescueSQL(strings.Replace(query, "FROM c", "FROM c LIMIT 1", 1))
	_, changedLiteral := rescueSQL(strings.Replace(query, "'a  b'", "'a b'", 1))
	if len(hash) != 64 || same != hash || changedOuter == hash || changedLiteral == hash {
		t.Fatalf("whole-statement fingerprint mismatch: %q %q %q %q", hash, same, changedOuter, changedLiteral)
	}
}

func TestRescueWriterSource(t *testing.T) {
	const body = `package fixture
import qdb "` + generatedQueries + `"
type ordinary struct {}
func (ordinary) RecordOperatorSignal() {}
type foreign struct { q *qdb.Queries }
const head = "UPDATE public.outbox_" + "jobs "
const update = head + "SET status='failed'"
type Batch struct{}
func (*Batch) Queue(string) {}
func (s *foreign) run(batch *Batch) {
	ordinary{}.RecordOperatorSignal()
	s.q.RecordOperatorSignal()
	another := s.q.RecordOperatorSignal
	another()
	batch.Queue(update)
	batch.Queue("WITH gone AS (DELETE FROM operator_tasks RETURNING id) SELECT * FROM gone")
	batch.Queue((update))
	chosen := update
	batch.Queue(chosen)
	batch.Queue(chosen)
	batch.Queue("SELECT * FROM operator_tasks FOR UPDATE")
}
`
	dir := "internal/modules/notifications/infrastructure"
	name := dir + "/fixture.go"
	fs := token.NewFileSet()
	src, err := parser.ParseFile(fs, name, body, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Type-check the fixture with a stub generated package. The repository
	// test uses the real compiled package and its actual dependencies.
	qsrc, err := parser.ParseFile(fs, "generated.go", "package sqlc; type Queries struct{}; func (*Queries) RecordOperatorSignal() {}", 0)
	if err != nil {
		t.Fatal(err)
	}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check(generatedQueries, fs, []*ast.File{qsrc}, nil)
	if err != nil {
		t.Fatal(err)
	}
	conf.Importer = singleRescueImport{pkg}
	query := canonicalWrite{"db/queries/case_response.sql:RecordOperatorSignal", "whole-query-hash", []sqlWrite{{"operator_tasks", "INSERT"}}}
	got, err := rescueGoSites(&conf, fs, root+dir, []*ast.File{src}, map[string]canonicalWrite{"RecordOperatorSignal": query})
	if err != nil {
		t.Fatal(err)
	}
	_, updateHash := rescueSQL("UPDATE public.outbox_jobs SET status='failed'")
	_, cteHash := rescueSQL("WITH gone AS (DELETE FROM operator_tasks RETURNING id) SELECT * FROM gone")
	for site, count := range map[writeSite]int{
		{name, "foreign.run", query.source, "call", "operator_tasks", "INSERT", query.hash}:             1,
		{name, "foreign.run", query.source, "method-reference", "operator_tasks", "INSERT", query.hash}: 1,
		{name, "foreign.run", "inline", "argument:Queue", "outbox_jobs", "UPDATE", updateHash}:          2,
		{name, "foreign.run", "inline", "argument:Queue", "operator_tasks", "DELETE", cteHash}:          1,
		{name, "foreign.run", "inline", "string-expression", "outbox_jobs", "UPDATE", updateHash}:       1,
	} {
		if got[site] != count {
			t.Errorf("site %+v: got %d, want %d", site, got[site], count)
		}
	}
	if len(got) != 5 {
		t.Errorf("unexpected sites: %+v", got)
	}
	rejected := strings.Join(rescueWriterIssues(got, nil), "\n")
	for _, want := range []string{"INSERT operator_tasks via db/queries/", "DELETE operator_tasks via inline", "UPDATE outbox_jobs via inline"} {
		if !strings.Contains(rejected, want) {
			t.Errorf("expected %q in foreign diagnostics: %s", want, rejected)
		}
	}
	known := writeSite{name, "foreign.run", "inline", "argument:Queue", "outbox_jobs", "UPDATE", updateHash}
	extracted := known
	extracted.use = "string-expression"
	rejected = strings.Join(rescueWriterIssues(map[writeSite]int{extracted: 1}, map[writeSite]int{known: 1}), "\n")
	if !strings.Contains(rejected, "foreign write") || !strings.Contains(rejected, "stale exception") {
		t.Errorf("an extracted SQL variable must not inherit the direct argument's exception: %s", rejected)
	}
}

type singleRescueImport struct{ pkg *types.Package }

func (i singleRescueImport) Import(string) (*types.Package, error) { return i.pkg, nil }

func TestRescueDebtIsExact(t *testing.T) {
	known := writeSite{"internal/modules/notifications/infrastructure/response.go", "Delivery.Signal", "db/queries/test.sql:RecordOperatorSignal", "call", "operator_tasks", "INSERT", "whole-query-hash"}
	owner := writeSite{"internal/modules/messaging/infrastructure/send.go", "Store.send", "inline", "argument:Queue", "outbox_jobs", "INSERT", "owner-hash"}
	moved, changed, extra, indirect := known, known, known, known
	indirect.use = "method-reference"
	moved.scope, changed.hash, extra.table = "Other.Signal", "changed-hash", "outbox_jobs"
	for _, tc := range []struct {
		name string
		got  map[writeSite]int
		want []string
	}{
		{"exact plus same-context Messaging", map[writeSite]int{known: 1, owner: 1}, nil},
		{"new foreign generated", map[writeSite]int{known: 1, extra: 1}, []string{"foreign write"}},
		{"moved scope", map[writeSite]int{moved: 1}, []string{"foreign write", "stale exception"}},
		{"same scope changed whole query", map[writeSite]int{changed: 1}, []string{"foreign write", "stale exception"}},
		{"same scope extracted method", map[writeSite]int{indirect: 1}, []string{"foreign write", "stale exception"}},
		{"extra occurrence", map[writeSite]int{known: 2}, []string{"count 2, allowed 1"}},
		{"no longer used", map[writeSite]int{}, []string{"stale exception"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := rescueWriterIssues(tc.got, map[writeSite]int{known: 1})
			if len(lines) != len(tc.want) {
				t.Fatalf("got %v, want diagnostics %v", lines, tc.want)
			}
			for _, expected := range tc.want {
				if !strings.Contains(strings.Join(lines, "\n"), expected) {
					t.Errorf("expected %q in %v", expected, lines)
				}
			}
		})
	}
}

func TestRescueWriteExceptionInventory(t *testing.T) {
	const prefix = rescueExceptionsStart + "\n" + rescueExceptionsHeader + "\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n"
	row := "| `internal/modules/deletion/example.go` | `eraseCase` | `inline` | `argument:Exec` | `outbox_jobs` | `DELETE` | `" +
		strings.Repeat("1", 64) + "` | `1` | current workflow | move to Rescue | cleanup fixture |\n"
	if got, err := rescueExceptions(prefix + row + rescueExceptionsEnd); err != nil || len(got) != 1 {
		t.Fatalf("expected one parsed exception, got %v, err %v", got, err)
	}
	for _, invalid := range []string{
		row + row,
		strings.Replace(row, "`argument:Exec`", "`string-expression`", 1),
		strings.Replace(row, "`1`", "`0`", 1),
		strings.Replace(row, strings.Repeat("1", 64), "bad-hash", 1),
		strings.Replace(row, "cleanup fixture", "", 1),
	} {
		if _, err := rescueExceptions(prefix + invalid + rescueExceptionsEnd); err == nil {
			t.Errorf("accepted invalid exception: %q", invalid)
		}
	}
}

func TestRescueCanonicalMutators(t *testing.T) {
	path := "db/queries/example.sql"
	const facts = `-- name: Read :one
SELECT * FROM public.outbox_jobs FOR UPDATE;
  -- name: Record :exec
WITH changed AS (DELETE FROM public.outbox_jobs RETURNING id)
SELECT id FROM changed;`
	got, err := rescueCanonicalQueries(fstest.MapFS{path: &fstest.MapFile{Data: []byte(facts)}})
	if err != nil || len(got) != 1 || got["Record"].source != path+":Record" ||
		!slices.Equal(got["Record"].writes, []sqlWrite{{"outbox_jobs", "DELETE"}}) {
		t.Fatalf("unexpected canonical mutators %+v, err %v", got, err)
	}
	wrongName := strings.Replace(facts, "name: Record", "name: record_queue", 1)
	if _, err := rescueCanonicalQueries(fstest.MapFS{path: &fstest.MapFile{Data: []byte(wrongName)}}); err == nil ||
		!strings.Contains(err.Error(), "exact exported Go method name") {
		t.Fatalf("missed differently spelled mutator: %v", err)
	}
}
