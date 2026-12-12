package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strconv"
	"strings"
	"testing"
)

// Keep this list shrinking. Remove the entry and the old package together.
// Counts cover transport files, database-facing files and exported row returns.
type footprint struct{ ginFiles, databaseFiles, rowReturns int }

var migration = map[string]footprint{
	"admin":         {22, 35, 85},
	"cases":         {6, 8, 0}, // Messages, inbox and devices only.
	"deletion":      {1, 8, 18},
	"geo":           {2, 4, 0},
	"media":         {2, 5, 22},
	"messaging":     {0, 1, 0},
	"moderation":    {1, 2, 15},
	"notifications": {0, 5, 0},
	"publicconfig":  {1, 1, 0},
	"responders":    {3, 4, 0},
}

func inspectImports(file *ast.File) map[string]string {
	imports := make(map[string]string)
	for _, spec := range file.Imports {
		pkg, _ := strconv.Unquote(spec.Path.Value)
		name := path.Base(pkg)
		if pkg == "github.com/jackc/pgx/v5" {
			name = "pgx"
		}
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[pkg] = name
	}
	return imports
}

func rowReturns(file *ast.File, imports map[string]string) int {
	name, ok := imports["github.com/jackc/pgx/v5"]
	if !ok {
		return 0
	}
	count := 0
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !fn.Name.IsExported() || fn.Type.Results == nil {
			continue
		}
		ast.Inspect(fn.Type.Results, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && (selector(sel, name, "Row") || selector(sel, name, "Rows")) {
				count++
			}
			return true
		})
	}
	return count
}

func databaseImport(pkg string) bool {
	return pkg == "database/sql" || strings.HasPrefix(pkg, "github.com/jackc/pgx/") ||
		pkg == root+"generated/sqlc" || pkg == root+"platform/dbtx" || strings.HasSuffix(pkg, "/internal/postgres")
}

func TestLegacyFootprint(t *testing.T) {
	observed := make(map[string]footprint)
	productionFiles(t, "internal", func(name string, file *ast.File) {
		parts := strings.Split(path.Dir(name), "/")
		if len(parts) < 2 {
			return
		}
		module := parts[1]
		switch module {
		case "app", "architecture", "integration", "modules", "platform", "requestmeta", "value":
			return
		}
		if _, exists := migration[module]; !exists {
			t.Errorf("%s: unexpected legacy module, use internal/modules", name)
			return
		}
		f := observed[module]
		imports := inspectImports(file)
		if len(parts) == 2 {
			if _, ok := imports["github.com/gin-gonic/gin"]; ok {
				f.ginFiles++
			}
			for pkg := range imports {
				if databaseImport(pkg) {
					f.databaseFiles++
					break
				}
			}
		}
		if strings.HasSuffix(path.Dir(name), "/internal/postgres") {
			f.rowReturns += rowReturns(file, imports)
		}
		observed[module] = f
	})
	for name, want := range migration {
		got, ok := observed[name]
		t.Logf("%s: %+v", name, got)
		if !ok || got != want {
			t.Errorf("%s: got %+v, expected %+v. Remove resolved exceptions and reject new ones", name, got, want)
		}
	}
}

const modules = root + "modules/"

// Module roots wire their own packages. Only contract packages may cross
// capabilities. No private layer can import its own composition root.
func allowed(module, layer, pkg string) bool {
	if pkg == root+"value" {
		return true
	}
	if strings.HasPrefix(pkg, modules) {
		owner, sub, _ := strings.Cut(strings.TrimPrefix(pkg, modules), "/")
		if owner != module {
			return sub == "contract" && layer != "domain" && layer != "contract"
		}
		if sub == "contract" {
			return layer != "domain"
		}
		if !strings.HasPrefix(sub, "internal/") {
			return false
		}
		target, _, _ := strings.Cut(strings.TrimPrefix(sub, "internal/"), "/")
		if target == layer || layer == "wiring" {
			return true
		}
		switch target {
		case "domain":
			return layer == "application" || layer == "infrastructure"
		case "application":
			return layer == "transport" || layer == "infrastructure"
		}
		return false
	}
	switch layer {
	case "domain", "contract", "application":
		if pkg == "net/mail" {
			// Parse mailbox syntax for sign-in, staff and erasure. No SMTP client.
			return module == "identity" && layer == "contract"
		}
		if pkg == "context" {
			return layer != "domain"
		}
		return pureDependency(module, "domain", pkg) && !strings.HasPrefix(pkg, root)
	case "transport", "infrastructure", "wiring":
		if layer == "transport" && databaseImport(pkg) {
			return false
		}
		if layer == "infrastructure" && pkg == "github.com/gin-gonic/gin" {
			return false
		}
		if !strings.HasPrefix(pkg, root) {
			return true
		}
		if strings.HasPrefix(pkg, root+"platform/") {
			return layer != "transport" || pkg == root+"platform/http" || strings.HasPrefix(pkg, root+"platform/http/")
		}
		return (layer != "transport" && pkg == root+"generated/sqlc") || pkg == root+"requestmeta"
	}
	return false
}

func moduleViolation(dir string, file *ast.File) string {
	module, sub, _ := strings.Cut(strings.TrimPrefix(dir, "internal/modules/"), "/")
	layer := "wiring"
	switch {
	case sub == "":
	case sub == "contract":
		layer = "contract"
	case strings.HasPrefix(sub, "internal/"):
		layer, _, _ = strings.Cut(strings.TrimPrefix(sub, "internal/"), "/")
		switch layer {
		case "application", "domain", "infrastructure", "transport":
		default:
			return "unknown private layer"
		}
	default:
		return "only contract and composition may be public"
	}
	imports := inspectImports(file)
	for pkg, alias := range imports {
		if alias == "." || !allowed(module, layer, pkg) {
			return layer + " cannot import " + pkg
		}
	}
	if rowReturns(file, imports) > 0 {
		return "repository exposes a database row"
	}
	return ""
}

// Aggregate imports from all files so a helper or a second file cannot
// introduce a database dependency into a transport package.
type dependencies map[string][]string

func (g dependencies) databasePath(pkg string, visited map[string]bool) []string {
	if databaseImport(pkg) {
		return []string{pkg}
	}
	if visited[pkg] {
		return nil
	}
	visited[pkg] = true
	for _, dep := range g[pkg] {
		if route := g.databasePath(dep, visited); route != nil {
			return append([]string{pkg}, route...)
		}
	}
	return nil
}

func TestTargetPackages(t *testing.T) {
	graph := make(dependencies)
	productionFiles(t, "internal", func(name string, file *ast.File) {
		dir := path.Dir(name)
		pkg := root + strings.TrimPrefix(dir, "internal/")
		for dep := range inspectImports(file) {
			graph[pkg] = append(graph[pkg], dep)
		}
		if dir == "internal/value" {
			for dep := range inspectImports(file) {
				if !pureDependency("", "domain", dep) {
					t.Errorf("%s: shared value depends on %s", name, dep)
				}
			}
		}
		if !strings.HasPrefix(name, "internal/modules/") {
			return
		}
		if reason := moduleViolation(dir, file); reason != "" {
			t.Errorf("%s: %s", name, reason)
		}
	})
	for pkg := range graph {
		transport := strings.HasPrefix(pkg, modules) && strings.Contains(pkg+"/", "/internal/transport/")
		if !transport && pkg != root+"platform/http" && pkg != root+"requestmeta" {
			continue
		}
		if route := graph.databasePath(pkg, make(map[string]bool)); route != nil {
			t.Errorf("database dependency in transport: %s", strings.Join(route, " -> "))
		}
	}
}

func TestDatabasePath(t *testing.T) {
	const handler = modules + "cases/internal/transport/http"
	const helper = root + "platform/http"
	graph := dependencies{handler: {"net/http", helper}, helper: {"context"}}
	if path := graph.databasePath(handler, map[string]bool{}); path != nil {
		t.Fatalf("unexpected route: %v", path)
	}
	graph[helper] = append(graph[helper], "github.com/jackc/pgx/v5/pgxpool")
	if path := graph.databasePath(handler, map[string]bool{}); len(path) != 3 {
		t.Errorf("missed helper dependency: %v", path)
	}
}

func TestTargetExamples(t *testing.T) {
	const prefix = "internal/modules/cases/"
	for _, tc := range []struct {
		dir, source string
		allowed     bool
	}{
		{"internal/transport/http", "import \"github.com/gin-gonic/gin\"", true},
		{"internal/transport/http", "import pool \"github.com/jackc/pgx/v5/pgxpool\"\ntype Handler struct{ db *pool.Pool }", false},
		{"internal/application/command", "import \"" + modules + "cases/internal/domain\"", true},
		{"internal/application/query", "import \"" + root + "generated/sqlc\"", false},
		{"internal/application", "import \"" + modules + "identity/contract\"", true},
		{"internal/application", "import \"" + modules + "identity/internal/application\"", false},
		{"internal/application", "import \"" + modules + "cases/internal/infrastructure/postgres\"", false},
		{"internal/domain", "import \"net/http\"", false},
		{"contract", "import \"github.com/jackc/pgx/v5/pgtype\"", false},
		{"internal/infrastructure/postgres", "import db \"github.com/jackc/pgx/v5\"\nfunc (r Store) Get() (db.Rows,error)", false},
		{"internal/infrastructure/postgres", "import db \"github.com/jackc/pgx/v5\"\nfunc (r Store) Get() (Case,error)", true},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "example.go", "package example\n"+tc.source, 0)
		if err != nil {
			t.Fatal(err)
		}
		if reason := moduleViolation(prefix+tc.dir, f); (reason == "") != tc.allowed {
			t.Errorf("%s %s: allowed=%t, violation=%q", tc.dir, tc.source, tc.allowed, reason)
		}
	}
}
