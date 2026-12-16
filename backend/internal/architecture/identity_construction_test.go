package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"testing"
)

func identityConstructors(name string, file *ast.File) map[string]int {
	imports := inspectImports(file)
	out := map[string]int{}
	for _, pkg := range []string{modules + "identity", modules + "identity/wiring/postgres"} {
		alias, ok := imports[pkg]
		if !ok {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && selector(sel, alias, "New") {
				out[name+" -> "+pkg]++
			}
			return true
		})
	}
	return out
}

func TestIdentityConstructionSites(t *testing.T) {
	actual := map[string]int{}
	productionFiles(t, "internal", func(name string, file *ast.File) {
		maps.Copy(actual, identityConstructors(name, file))
	})
	want := map[string]int{
		"internal/app/api.go -> " + modules + "identity/wiring/postgres":                 1,
		"internal/modules/identity/wiring/postgres/module.go -> " + modules + "identity": 1,
	}
	if !maps.Equal(actual, want) {
		t.Fatalf("unexpected Identity construction sites: %v", actual)
	}
	const witness = `package fixture
import direct "` + modules + `identity"
import alternate "` + modules + `identity/wiring/postgres"
import identity "` + modules + `geo/wiring/postgres"
var candidate = alternate.New
var unauthorized = direct.New
var other = identity.New
`
	f := "internal/app/fixture.go"
	file, err := parser.ParseFile(token.NewFileSet(), f, witness, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]int{
		f + " -> " + modules + "identity/wiring/postgres": 1,
		f + " -> " + modules + "identity":                 1,
	}
	if got := identityConstructors(f, file); !maps.Equal(got, want) {
		t.Fatalf("Identity constructor detection missed an alias or counted another module: %v", got)
	}
}
