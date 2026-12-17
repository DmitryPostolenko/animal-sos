package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"testing"
)

// Only Rescue assembles mobile Media. The app still owns the separate
// worker registration and binds Staff and Erasure to existing transactions.
func mediaConstructionSites(name string, file *ast.File) map[string]int {
	imports := inspectImports(file)
	found := map[string]int{}
	for pkg, methods := range map[string][]string{
		modules + "media":                  {"New", "NewWorker"},
		modules + "media/wiring/postgres":  {"New", "NewWorker", "StaffModeration", "Erasure"},
		modules + "rescue/wiring/postgres": {"RegisterMobileMedia"},
	} {
		alias, ok := imports[pkg]
		if !ok {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if sel, ok := node.(*ast.SelectorExpr); ok {
				for _, method := range methods {
					if selector(sel, alias, method) {
						found[name+" -> "+pkg+"."+method]++
					}
				}
			}
			return true
		})
	}
	return found
}

func TestRescueMediaConstructionSites(t *testing.T) {
	actual := map[string]int{}
	productionFiles(t, "internal", func(name string, file *ast.File) {
		maps.Copy(actual, mediaConstructionSites(name, file))
	})
	const entry = modules + "media/wiring/postgres."
	want := map[string]int{
		"internal/app/api.go -> " + modules + "rescue/wiring/postgres.RegisterMobileMedia": 1,
		rescueConversations + "/mobile_media.go -> " + entry + "New":                       1,
		mediaPostgresWiring + "/module.go -> " + modules + "media.New":                     1,
		"internal/app/media_worker.go -> " + entry + "NewWorker":                           1,
		mediaPostgresWiring + "/worker.go -> " + modules + "media.NewWorker":               1,
		"internal/app/api.go -> " + entry + "StaffModeration":                              1,
		"internal/app/api.go -> " + entry + "Erasure":                                      1,
		"internal/app/worker.go -> " + entry + "Erasure":                                   1,
		"internal/app/deletion.go -> " + entry + "Erasure":                                 1,
	}
	if !maps.Equal(actual, want) {
		t.Fatalf("unexpected Media assembly: %v", actual)
	}
	const witness = `package fixture
import alt "` + modules + `media/wiring/postgres"
import media "` + modules + `geo/wiring/postgres"
var route=alt.New
var jobs=alt.NewWorker
var unrelated=media.New`
	file, err := parser.ParseFile(token.NewFileSet(), "fixture.go", witness, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]int{"fixture.go -> " + entry + "New": 1, "fixture.go -> " + entry + "NewWorker": 1}
	if got := mediaConstructionSites("fixture.go", file); !maps.Equal(got, expected) {
		t.Fatalf("unexpected aliased Media construction sites: %v", got)
	}
}
