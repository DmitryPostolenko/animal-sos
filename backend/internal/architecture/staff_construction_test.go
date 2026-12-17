package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"testing"
)

const staffPostgresWiring = "internal/modules/staff/wiring/postgres"

// The staff HTTP, bootstrap and sweep use their original top-level entry points.
func staffAssemblySites(name string, file *ast.File) map[string]int {
	imports := inspectImports(file)
	out := map[string]int{}
	for pkg, methods := range map[string][]string{
		modules + "staff":                 {"New"},
		modules + "staff/wiring/postgres": {"New", "Bootstrap", "Prune", "ErasureGrants"},
	} {
		alias, ok := imports[pkg]
		if !ok {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				for _, method := range methods {
					if selector(sel, alias, method) {
						out[name+" -> "+pkg+"."+method]++
					}
				}
			}
			return true
		})
	}
	return out
}

func TestStaffAssemblySites(t *testing.T) {
	actual := map[string]int{}
	productionFiles(t, "internal", func(name string, file *ast.File) {
		maps.Copy(actual, staffAssemblySites(name, file))
	})
	const wiring = modules + "staff/wiring/postgres."
	want := map[string]int{
		"internal/app/api.go -> " + wiring + "New":                     1,
		"internal/app/api.go -> " + wiring + "ErasureGrants":           1,
		"internal/app/admin_bootstrap.go -> " + wiring + "Bootstrap":   1,
		"internal/app/worker.go -> " + wiring + "Prune":                1,
		"internal/app/worker.go -> " + wiring + "ErasureGrants":        1,
		"internal/app/deletion.go -> " + wiring + "ErasureGrants":      1,
		staffPostgresWiring + "/module.go -> " + modules + "staff.New": 1,
	}
	if !maps.Equal(actual, want) {
		t.Fatalf("unexpected Staff wiring: %v", actual)
	}
	const witness = `package fixture
import alt "` + modules + `staff/wiring/postgres"
import staff "` + modules + `media/wiring/postgres"
var actual = alt.ErasureGrants
var other = staff.New`
	file, err := parser.ParseFile(token.NewFileSet(), "fixture.go", witness, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if got := staffAssemblySites("fixture.go", file); !maps.Equal(got, map[string]int{"fixture.go -> " + wiring + "ErasureGrants": 1}) {
		t.Fatalf("unexpected aliased Staff binding: %v", got)
	}
}
