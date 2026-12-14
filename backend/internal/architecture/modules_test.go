package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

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

func databaseImport(pkg string) bool {
	return pkg == "database/sql" || strings.HasPrefix(pkg, "database/sql/") || strings.HasPrefix(pkg, "github.com/jackc/pgx/") ||
		pkg == root+"generated/sqlc" || pkg == root+"platform/dbtx" || pkg == root+"platform/database" || pkg == root+"platform/unitofwork"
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
		if layer == "application" && (pkg == "encoding/base64" || pkg == "encoding/base32" || pkg == "net/url") {
			// Cursor and digest codecs, query strings and URL syntax only.
			return true
		}
		if pkg == "net/mail" {
			// Parse mailbox syntax for sign-in, staff and erasure. No SMTP client.
			return module == "identity" && layer == "contract"
		}
		if pkg == "context" {
			return layer != "domain"
		}
		return pureDependency(pkg)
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
		if databaseImport(pkg) && !postgresAdapter(dir) {
			// A composition root may bind a transaction or pool, never a generated query.
			if layer != "wiring" || (pkg != "github.com/jackc/pgx/v5" && pkg != "github.com/jackc/pgx/v5/pgxpool") {
				return "database dependency outside PostgreSQL adapter: " + pkg
			}
		}
		if alias == "." || !allowed(module, layer, pkg) {
			return layer + " cannot import " + pkg
		}
	}
	return checkFile(dir, file)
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

func packageViolation(dir string, file *ast.File) string {
	if strings.HasPrefix(dir, "internal/modules/") {
		return moduleViolation(dir, file)
	}
	switch dir {
	case "internal/value":
		for pkg := range inspectImports(file) {
			if !pureDependency(pkg) {
				return "shared value depends on " + pkg
			}
		}
	case "internal/app", "internal/app/internal/postgres", "internal/requestmeta", "internal/platform":
	default:
		if !strings.HasPrefix(dir, "internal/platform/") {
			return "unexpected package outside the module tree"
		}
	}
	for pkg, alias := range inspectImports(file) {
		if alias == "." {
			return "dot import hides dependency " + pkg
		}
		if strings.HasPrefix(pkg, modules) && dir != "internal/app" {
			return "a platform package depends on a capability"
		}
		if pkg == root+"generated/sqlc" && dir != "internal/platform/database" {
			return "generated queries outside database adapter"
		}
		if databaseImport(pkg) && dir != "internal/app" && dir != "internal/platform/dbtx" && dir != "internal/platform/database" && dir != "internal/platform/unitofwork" && !postgresAdapter(dir) {
			return "database dependency outside database adapter"
		}
	}
	return checkFile(dir, file)
}

// TestApplicationPorts keeps the independent test suite free of driver or
// transport fixtures. Live integrations belong in the integration suite.
func TestApplicationPorts(t *testing.T) {
	files := os.DirFS("../modules")
	err := fs.WalkDir(files, ".", func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() || !strings.Contains(path, "/internal/application/") || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, data, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for dep := range inspectImports(file) {
			if databaseImport(dep) || dep == "github.com/gin-gonic/gin" || strings.Contains(dep, "/internal/infrastructure/") || strings.Contains(dep, "/internal/transport/") {
				t.Errorf("%s: application tests must use independent ports instead of %s", path, dep)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestModuleBoundaries(t *testing.T) {
	graph := make(dependencies)
	owners := make(map[string]bool)
	productionFiles(t, "internal", func(name string, file *ast.File) {
		dir := path.Dir(name)
		pkg := root + strings.TrimPrefix(dir, "internal/")
		if strings.HasPrefix(pkg, modules) {
			owner, _, _ := strings.Cut(strings.TrimPrefix(pkg, modules), "/")
			owners[modules+owner] = true
		}
		// Keep even a package with no imports: an unwired layer is not absent.
		deps := graph[pkg]
		for dep := range inspectImports(file) {
			deps = append(deps, dep)
		}
		graph[pkg] = deps
		if reason := packageViolation(dir, file); reason != "" {
			t.Errorf("%s: %s", name, reason)
		}
	})
	for pkg := range graph {
		transport := strings.HasPrefix(pkg, modules) && strings.Contains(pkg+"/", "/internal/transport/")
		if !transport && pkg != root+"platform" && !strings.HasPrefix(pkg, root+"platform/http") && pkg != root+"requestmeta" {
			continue
		}
		if route := graph.databasePath(pkg, make(map[string]bool)); route != nil {
			t.Errorf("database dependency in transport: %s", strings.Join(route, " -> "))
		}
	}
	for owner := range owners {
		if reason := graph.wiringViolation(owner); reason != "" {
			t.Errorf("%s: %s", owner, reason)
		}
	}
}

func (g dependencies) wiringViolation(owner string) string {
	if len(g[owner]) == 0 {
		return "missing composition root"
	}
	app, domain := owner+"/internal/application", owner+"/internal/domain"
	if !g.reaches(owner, app, map[string]bool{}) {
		return "application is not wired"
	}
	// ADR 0010: only this public projection may omit a domain. A query
	// package name alone is not evidence of a stateless read.
	if owner == modules+"publicconfig" {
		query, http := app+"/query", owner+"/internal/transport/http"
		for _, pkg := range []string{query, http} {
			if _, exists := g[pkg]; !exists || !slices.Contains(g[owner], pkg) {
				return "public read must wire " + pkg
			}
		}
		for pkg := range g {
			if strings.HasPrefix(pkg, owner+"/internal/") && pkg != query && pkg != http && pkg != domain {
				return "unexpected private package in public read: " + pkg
			}
		}
		if route := g.databasePath(owner, map[string]bool{}); route != nil {
			return "database dependency in public read: " + strings.Join(route, " -> ")
		}
		if _, exists := g[domain]; !exists {
			return ""
		}
	}
	if !g.reaches(owner, domain, map[string]bool{}) {
		return "domain is not wired"
	}
	return ""
}

func (g dependencies) reaches(pkg, target string, seen map[string]bool) bool {
	if pkg == target || strings.HasPrefix(pkg, target+"/") {
		return true
	}
	if seen[pkg] {
		return false
	}
	seen[pkg] = true
	for _, dep := range g[pkg] {
		if g.reaches(dep, target, seen) {
			return true
		}
	}
	return false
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

func TestSimpleReadWiring(t *testing.T) {
	const owner = modules + "publicconfig"
	const query = owner + "/internal/application/query"
	const http = owner + "/internal/transport/http"
	const domain = owner + "/internal/domain"
	const helper = root + "platform/http"
	for _, tc := range []struct {
		name    string
		replace dependencies
		allowed bool
	}{
		{"projection only", nil, true},
		{"wired domain", dependencies{domain: nil, query: {domain}}, true},
		{"disconnected domain", dependencies{domain: nil}, false},
		{"missing root", dependencies{owner: nil}, false},
		{"missing query", dependencies{owner: {http}, http: {helper}}, false},
		{"query only through transport", dependencies{owner: {http}}, false},
		{"missing transport", dependencies{owner: {query}}, false},
		{"command", dependencies{owner + "/internal/application/command": nil}, false},
		{"repository", dependencies{owner + "/internal/infrastructure/postgres": nil}, false},
		{"pool in wiring", dependencies{owner: {query, http, "github.com/jackc/pgx/v5/pgxpool"}}, false},
		{"indirect transaction", dependencies{helper: {root + "platform/unitofwork"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			graph := dependencies{
				owner: {query, http, modules + "geo/contract"},
				query: {"context", root + "value", modules + "geo/contract", modules + "cases/contract"},
				http:  {query, helper, "github.com/gin-gonic/gin"},
			}
			maps.Copy(graph, tc.replace)
			if reason := graph.wiringViolation(owner); (reason == "") != tc.allowed {
				t.Errorf("allowed=%t, violation=%q", tc.allowed, reason)
			}
		})
	}
	const other = modules + "cases"
	graph := dependencies{other: {other + "/internal/application/query", other + "/internal/transport/http"}}
	if reason := graph.wiringViolation(other); reason != "domain is not wired" {
		t.Errorf("other modules must still wire a domain: %q", reason)
	}
}

func TestTargetExamples(t *testing.T) {
	const prefix = "internal/modules/cases/"
	for _, tc := range []struct {
		dir, source string
		allowed     bool
	}{
		{"internal/transport/http", "import \"github.com/gin-gonic/gin\"", true},
		{"internal/application/query", `import (
			"context"
			geo "` + modules + `geo/contract"
			"` + root + `value"
		)
		type Settings struct{ Regions []value.ID }
		func Load(ctx context.Context, regions geo.EnabledRegions) (Settings, error) {
			ids, err := regions.ListEnabledRegionIDs(ctx)
			return Settings{Regions: ids}, err
		}`, true},
		{"internal/application/query", "import \"github.com/gin-gonic/gin\"", false},
		{"internal/application/query", "import \"" + root + "platform/unitofwork\"", false},
		{"internal/transport/http", "import \"" + root + "platform/unitofwork\"", false},
		{"internal/transport/http", "import \"" + modules + "geo/internal/application/query\"", false},
		{"internal/infrastructure/postgres", "import \"" + root + "platform/unitofwork\"", true},
		{"internal/infrastructure/provider", "import \"github.com/jackc/pgx/v5\"", false},
		{"internal/application/command", "import \"github.com/gin-gonic/gin\"", false},
		{"internal/application/query", "import \"github.com/jackc/pgx/v5/pgxpool\"", false},
		{"internal/domain", "import \"" + modules + "cases/contract\"", false},
		{"internal/domain", "import \"os\"", false},
		{"internal/application", "import \"" + modules + "identity\"", false},
		{"internal/application", "const q=`DELETE FROM cases`", false},
		{"internal/postgres", "import \"github.com/jackc/pgx/v5\"", false},
		{"internal/infrastructure/postgres", "import tag \"github.com/jackc/pgx/v5/pgconn\"\nfunc (r Store) Write() (tag.CommandTag,error)", false},
		{"internal/infrastructure/postgres", "import rows \"" + root + "generated/sqlc\"\nfunc (r Store) Read() ([]rows.Case,error)", false},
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
