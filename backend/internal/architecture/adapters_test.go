package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const workloadPostgresPath = "app/workload/postgres"

func postgresAdapter(dir string) bool {
	if dir == "internal/"+workloadPostgresPath {
		return true
	}
	owner, sub, ok := strings.Cut(strings.TrimPrefix(dir, "internal/modules/"), "/")
	if !ok || !strings.HasPrefix(dir, "internal/modules/") {
		return false
	}
	layer, valid := moduleLayer(owner, sub)
	if !valid {
		return false
	}
	const prefix = "infrastructure/postgres"
	return layer == "infrastructure" && (sub == prefix || strings.HasPrefix(sub, prefix+"/"))
}

// Reject driver results even when nested in a pointer, slice or generic result.
// Transaction inputs on adapter constructors are intentionally separate.
func driverResult(file *ast.File, imports map[string]string) bool {
	drivers := map[string]bool{}
	for pkg, name := range imports {
		if databaseImport(pkg) {
			drivers[name] = true
		}
	}
	var exposed bool
	inspect := func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && drivers[pkg.Name] {
				exposed = true
			}
		}
		return !exposed
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.IsExported() && d.Type.Results != nil {
				ast.Inspect(d.Type.Results, inspect)
			}
		case *ast.GenDecl:
			// A type alias in a separate file must not hide an exported row type.
			for _, spec := range d.Specs {
				if typ, ok := spec.(*ast.TypeSpec); ok {
					switch typ.Type.(type) {
					case *ast.SelectorExpr, *ast.ArrayType, *ast.StarExpr, *ast.MapType:
						ast.Inspect(typ.Type, inspect)
					}
				}
			}
		}
	}
	return exposed
}

func checkFile(dir string, file *ast.File) string {
	imports := inspectImports(file)
	adapter := postgresAdapter(dir)
	if (adapter || strings.HasPrefix(dir, "internal/modules/") || dir == "internal/app") && driverResult(file, imports) {
		return "exported database result or driver alias"
	}
	owner, sub, _ := strings.Cut(strings.TrimPrefix(dir, "internal/modules/"), "/")
	layer, _ := moduleLayer(owner, sub)
	transport := layer == "transport" && strings.HasPrefix(sub+"/", "transport/http/") ||
		dir == "internal/platform" || dir == "internal/platform/http" || dir == "internal/requestmeta"
	var violation string
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.SelectorExpr:
			gin, http := imports["github.com/gin-gonic/gin"], imports["net/http"]
			if !transport && (selector(node, gin, "Context") || selector(node, gin, "HandlerFunc") || selector(node, http, "ResponseWriter")) {
				violation = "move HTTP handling to transport"
			}
		case *ast.Field:
			// Only purpose-specific leaf packages may declare compatibility
			// JSON for persisted data or authenticated tokens.
			if directModuleLayout[owner] && layer == "application" && node.Tag != nil &&
				dir != "internal/modules/"+responderFingerprintPath && dir != "internal/modules/"+deletionCheckpointPath && dir != "internal/modules/"+staffCursorPath &&
				dir != "internal/modules/"+caseFingerprintPath && dir != "internal/modules/"+caseCursorPath {
				tag, _ := strconv.Unquote(node.Tag.Value)
				if _, ok := reflect.StructTag(tag).Lookup("json"); ok {
					violation = "move HTTP response tags to transport"
				}
			}
		case *ast.BasicLit:
			if node.Kind != token.STRING || adapter || dir == "internal/platform/dbtx" {
				break
			}
			literal, _ := strconv.Unquote(node.Value)
			if sqlStatement.MatchString(literal) {
				violation = "move SQL to the PostgreSQL adapter"
			}
		}
		return violation == ""
	})
	return violation
}

func TestBoundaryViolations(t *testing.T) {
	for dir, source := range map[string]string{
		"internal/modules/cases/infrastructure/postgres": "import db \"github.com/jackc/pgx/v5\"\ntype result = db.Row",
		"internal/modules/geo":                           "import db \"github.com/jackc/pgx/v5\"\nfunc Read() db.Rows",
		"internal/geo":                                   "const x=1",
		"internal/value":                                 "import \"net/http\"",
		"internal/platform":                              "import \"github.com/jackc/pgx/v5/pgxpool\"",
		"internal/platform/config":                       "import \"" + modules + "identity/contract\"",
		"internal/app":                                   "import h \"net/http\"\nfunc serve(w h.ResponseWriter){}",
		"internal/" + workloadPostgresPath:               "import db \"github.com/jackc/pgx/v5\"\nfunc Workload() db.Row",
		"internal/modules/cases":                         "import g \"github.com/gin-gonic/gin\"\nfunc serve(c *g.Context){}",
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "bad.go", "package bad\n"+source, 0)
		if err != nil {
			t.Fatal(err)
		}
		if packageViolation(dir, file) == "" {
			t.Errorf("accepted invalid %s", dir)
		}
	}
}

// The workload query crosses capability schemas for process telemetry only.
// Removing the nested internal must not make it storage for any other package.
func workloadPostgresImportViolation(dir string, file *ast.File) string {
	if dir == "internal/app" {
		return ""
	}
	adapter := root + workloadPostgresPath
	for pkg := range inspectImports(file) {
		if pkg == adapter || strings.HasPrefix(pkg, adapter+"/") {
			return pkg
		}
	}
	return ""
}

func TestWorkloadPostgresOwnership(t *testing.T) {
	goFiles(t, ".", true, func(name string, file *ast.File) {
		if pkg := workloadPostgresImportViolation(path.Dir(name), file); pkg != "" {
			t.Errorf("%s: %s belongs to app composition only", name, pkg)
		}
	})

	const adapter = root + workloadPostgresPath
	for _, tc := range []struct {
		dir, pkg string
		allowed  bool
	}{
		{"internal/app", adapter, true},
		{"internal/modules/cases/infrastructure/postgres", adapter, false},
		{"internal/modules/rescue/wiring/postgres", adapter, false},
		{"internal/platform/database", adapter, false},
		{"internal/integration", adapter, false},
		{"cmd/worker", adapter, false},
		{"internal/app/workload", adapter, false},
		{"internal/platform", adapter + "/helper", false},
		{"internal/platform", adapter + "extra", true},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "fixture.go", "package fixture\nimport adapted "+strconv.Quote(tc.pkg), parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		if violation := workloadPostgresImportViolation(tc.dir, file); (violation == "") != tc.allowed {
			t.Errorf("%s importing %s: allowed=%t, violation=%q", tc.dir, tc.pkg, tc.allowed, violation)
		}
	}
}
