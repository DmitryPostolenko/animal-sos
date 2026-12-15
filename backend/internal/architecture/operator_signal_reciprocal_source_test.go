package architecture

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

func TestOperatorSignalReciprocityTypedAndInlineSources(t *testing.T) {
	fset := token.NewFileSet()
	stub, err := parser.ParseFile(fset, "generated.go", "package sqlc; type Queries struct{}; func (*Queries) RecordOperatorSignal() {}", 0)
	if err != nil {
		t.Fatal(err)
	}
	check := types.Config{Importer: importer.Default()}
	pkg, err := check.Check(generatedQueries, fset, []*ast.File{stub}, nil)
	if err != nil {
		t.Fatal(err)
	}
	check.Importer = singleRescueImport{pkg}
	for _, tc := range []struct {
		name, body string
		wantIssues bool
	}{
		{"synthetic same-name method", "s.q.RecordOperatorSignal()", true},
		{"typed approved receiver", "s.real.RecordOperatorSignal()", false},
		{"nested raw inbox mutation", "s.real.RecordOperatorSignal(); exec(\"WITH glue AS (WITH gone AS (DELETE FROM public.in_app_notifications RETURNING id) SELECT id FROM gone) SELECT id FROM glue\")", true},
		{"static folded inbox update via batch", "s.real.RecordOperatorSignal(); Batch{}.Queue(prefix + \" SET read_at=now()\")", true},
		{"inbox read and quoted diagnostic", "s.real.RecordOperatorSignal(); exec(\"SELECT * FROM public.in_app_notifications FOR UPDATE; SELECT 'DELETE FROM public.in_app_notifications'\")", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := `package fixture
import qdb "` + generatedQueries + `"
type ordinary struct{}
func (ordinary) RecordOperatorSignal(){}
type Batch struct{}
func (Batch) Queue(string){}
func exec(string){}
const prefix="UPDATE public.in_app_"+"notifications"
type OutboxDelivery struct{q ordinary; real *qdb.Queries}
func(s OutboxDelivery) Signal(){ BODY }
`
			file, err := parser.ParseFile(fset, signalInboxSite.file, strings.Replace(src, "BODY", tc.body, 1), 0)
			if err != nil {
				t.Fatal(err)
			}
			queries := map[string]canonicalWrite{signalQueryName: {signalQuerySource, signalSQLSHA, []sqlWrite{{inboxTable, "INSERT"}}}}
			sites, err := boundedGoWriteSites(&check, fset, root+"modules/cases/internal/infrastructure/postgres", []*ast.File{file}, queries, inspectSignalInboxSQL)
			if err != nil {
				t.Fatal(err)
			}
			if issues := signalReciprocalIssues(sites, map[writeSite]int{signalInboxSite: 1}); (len(issues) > 0) != tc.wantIssues {
				t.Fatalf("unexpected typed reciprocal gate: %v", issues)
			}
		})
	}
}
