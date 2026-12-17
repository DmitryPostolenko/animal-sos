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

// Unknown owners and a second internal tree fail closed.
var directModuleLayout = map[string]bool{"cases": true, "deletion": true, "geo": true, "identity": true, "media": true, "messaging": true, "moderation": true, "notifications": true, "participants": true, "publicconfig": true, "rescue": true, "responders": true, "staff": true}

func moduleLayer(module, sub string) (string, bool) {
	if !directModuleLayout[module] {
		return "", false
	}
	switch sub {
	case "":
		return "wiring", true
	case "contract":
		return "contract", true
	case "wiring/postgres":
		return "postgres-wiring", module == "cases" || module == "deletion" || module == "geo" || module == "identity" || module == "media" || module == "messaging" || module == "moderation" || module == "notifications" || module == "rescue" || module == "participants" || module == "responders" || module == "staff"
	}
	if slices.Contains(strings.Split(sub, "/"), "internal") {
		return "", false
	}
	layer, _, _ := strings.Cut(sub, "/")
	switch layer {
	case "application", "domain", "infrastructure", "transport":
		return layer, true
	}
	return "", false
}

// Module roots wire their own packages. Only contract packages may cross
// capabilities. Only the explicit driver assembly can import its composition root.
func allowed(module, layer, pkg string) bool {
	if pkg == root+"value" {
		return true
	}
	if strings.HasPrefix(pkg, modules) {
		owner, sub, _ := strings.Cut(strings.TrimPrefix(pkg, modules), "/")
		target, known := moduleLayer(owner, sub)
		if !known {
			return false
		}
		if owner != module {
			// Rescue binds only the explicit Cases, Messaging and Media assemblies.
			if module == "rescue" && layer == "postgres-wiring" &&
				(owner == "cases" || owner == "messaging" || owner == "media") && sub == "wiring/postgres" {
				return true
			}
			if module == "participants" && layer == "postgres-wiring" && sub == "wiring/postgres" && owner == "responders" {
				return true
			}
			return target == "contract" && layer != "domain" && layer != "contract"
		}
		if target == "contract" {
			return layer != "domain"
		}
		if target == "postgres-wiring" {
			return false
		}
		if target == "wiring" {
			return layer == "postgres-wiring"
		}
		if target == layer || layer == "wiring" || layer == "postgres-wiring" {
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
	case "transport", "infrastructure", "wiring", "postgres-wiring":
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

const (
	responderFingerprintPath = "responders/application/command/fingerprint"
	caseFingerprintPath      = "cases/application/command/fingerprint"
	caseCursorPath           = "cases/application/query/cursor"
	casePostgresWiring       = "internal/modules/cases/wiring/postgres"
	casePostgresAdapter      = "internal/modules/cases/infrastructure/postgres"
	staffCursorPath          = "staff/application/cursor"
	deletionCheckpointPath   = "deletion/application/checkpoint"
	deletionPostgresAdapter  = "internal/modules/deletion/infrastructure/postgres"
	deletionPostgresWiring   = "internal/modules/deletion/wiring/postgres"
	mediaPostgresAdapter     = "internal/modules/media/infrastructure/postgres"
	mediaPostgresWiring      = "internal/modules/media/wiring/postgres"
)

func moduleViolation(dir string, file *ast.File) string {
	module, sub, _ := strings.Cut(strings.TrimPrefix(dir, "internal/modules/"), "/")
	layer, ok := moduleLayer(module, sub)
	if !ok {
		return "unknown or misplaced module package"
	}
	imports := inspectImports(file)
	for pkg, alias := range imports {
		if pkg == modules+responderFingerprintPath && dir != "internal/modules/responders/application/command" {
			return "responder v1 fingerprints are private to the writing use cases"
		}
		if pkg == modules+caseFingerprintPath && dir != "internal/modules/cases/application/command" {
			return "Case fingerprints are private to the writing use cases"
		}
		if pkg == modules+caseCursorPath && dir != "internal/modules/cases/application/query" {
			return "Case cursor formats are private to case queries"
		}
		if pkg == modules+staffCursorPath && dir != "internal/modules/staff/application" {
			return "Staff cursor formats are private to the Staff application"
		}
		if pkg == modules+deletionCheckpointPath && dir != "internal/modules/deletion/application" {
			return "the deletion checkpoint format is private to journal maintenance"
		}
		if pkg == root+"platform/moderationprojection" && !slices.Contains([]string{
			moderationPostgresWiring, moderationPostgresAdapter,
			notificationsPostgresWiring, notificationsPostgresAdapter,
		}, dir) {
			return "moderation projection contribution is restricted to trusted infrastructure composition"
		}
		if pkg == root+"platform/erasuretracking" && !slices.Contains([]string{
			mediaPostgresAdapter, mediaPostgresWiring,
			deletionPostgresWiring, deletionPostgresAdapter,
		}, dir) {
			return "media erasure tracking contribution is restricted to trusted infrastructure composition"
		}
		if pkg == root+"platform/erasurebatch" && !slices.Contains([]string{
			casePostgresWiring, casePostgresAdapter, deletionPostgresWiring, deletionPostgresAdapter,
		}, dir) {
			return "case erasure batch contribution is restricted to trusted infrastructure composition"
		}
		if databaseImport(pkg) && !postgresAdapter(dir) {
			// Only PostgreSQL wiring may bind a transaction or pool; queries stay in the adapter.
			if layer != "postgres-wiring" || (pkg != "github.com/jackc/pgx/v5" && pkg != "github.com/jackc/pgx/v5/pgxpool") {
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
	case "internal/app", "internal/" + workloadPostgresPath, "internal/requestmeta", "internal/platform":
	default:
		if !strings.HasPrefix(dir, "internal/platform/") {
			return "unexpected package outside the module tree"
		}
	}
	for pkg, alias := range inspectImports(file) {
		if pkg == root+"platform/moderationprojection" {
			return "moderation projection contribution is restricted to trusted infrastructure composition"
		}
		if pkg == root+"platform/erasuretracking" {
			return "media erasure tracking contribution is restricted to trusted infrastructure composition"
		}
		if pkg == root+"platform/erasurebatch" {
			return "case erasure batch contribution is restricted to trusted infrastructure composition"
		}
		if alias == "." {
			return "dot import hides dependency " + pkg
		}
		if strings.HasPrefix(pkg, modules) {
			if dir != "internal/app" {
				return "a platform package depends on a capability"
			}
			owner, sub, _ := strings.Cut(strings.TrimPrefix(pkg, modules), "/")
			layer, valid := moduleLayer(owner, sub)
			if !valid || (directModuleLayout[owner] && layer != "wiring" && layer != "contract" && layer != "postgres-wiring") {
				return "application composition must use the module entry point or its explicit PostgreSQL assembly"
			}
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
	err := fs.WalkDir(files, ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		owner, suffix, _ := strings.Cut(name, "/")
		layer, _ := moduleLayer(owner, path.Dir(suffix))
		if e.IsDir() || layer != "application" || !strings.HasSuffix(name, "_test.go") {
			return nil
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, data, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for dep := range inspectImports(file) {
			depOwner, depSub, _ := strings.Cut(strings.TrimPrefix(dep, modules), "/")
			depLayer, _ := moduleLayer(depOwner, depSub)
			if databaseImport(dep) || dep == "github.com/gin-gonic/gin" || depLayer == "infrastructure" || depLayer == "transport" || depLayer == "postgres-wiring" {
				t.Errorf("%s: application tests must use independent ports instead of %s", name, dep)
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
		owner, sub, _ := strings.Cut(strings.TrimPrefix(pkg, modules), "/")
		layer, _ := moduleLayer(owner, sub)
		transport := layer == "transport"
		directCore := directModuleLayout[owner] && (layer == "application" || layer == "domain" || layer == "contract" || layer == "wiring")
		if !transport && !directCore && pkg != root+"platform" && !strings.HasPrefix(pkg, root+"platform/http") && pkg != root+"requestmeta" {
			continue
		}
		if route := graph.databasePath(pkg, make(map[string]bool)); route != nil {
			t.Errorf("database dependency in transport or direct module core: %s", strings.Join(route, " -> "))
		}
	}
	for owner := range owners {
		if reason := graph.wiringViolation(owner); reason != "" {
			t.Errorf("%s: %s", owner, reason)
		}
	}
}

func (g dependencies) wiringViolation(owner string) string {
	if owner == modules+"deletion" {
		wiring := owner + "/wiring/postgres"
		adapter := owner + "/infrastructure/postgres"
		if !slices.Contains(g[wiring], owner) || !slices.Contains(g[wiring], adapter) ||
			!slices.Contains(g[wiring], adapter+"/staff") || !slices.Contains(g[root+"app"], wiring) {
			return "Deletion must bind its HTTP, Staff and cleanup work in PostgreSQL wiring"
		}
	}
	if owner == modules+"cases" {
		wiring := owner + "/wiring/postgres"
		adapter := owner + "/infrastructure/postgres"
		if !slices.Contains(g[wiring], owner) || !slices.Contains(g[wiring], adapter) ||
			!slices.Contains(g[wiring], adapter+"/staff") || !slices.Contains(g[root+"app"], wiring) {
			return "Cases must bind its mobile, worker, Staff and Erasure operations in PostgreSQL wiring"
		}
	}
	if owner == modules+"staff" {
		wiring := owner + "/wiring/postgres"
		adapter := owner + "/infrastructure/postgres"
		if !slices.Contains(g[wiring], owner) || !slices.Contains(g[wiring], adapter) ||
			!slices.Contains(g[root+"app"], wiring) {
			return "Staff must bind its routes, bootstrap, pruning and Erasure grants in PostgreSQL wiring"
		}
	}
	if owner == modules+"media" {
		wiring := owner + "/wiring/postgres"
		adapter := owner + "/infrastructure/postgres"
		if !slices.Contains(g[wiring], owner) || !slices.Contains(g[wiring], adapter) ||
			!slices.Contains(g[root+"app"], wiring) {
			return "Media must bind worker, Staff and Erasure operations in PostgreSQL wiring"
		}
	}
	if owner == modules+"identity" {
		wiring := owner + "/wiring/postgres"
		adapter := owner + "/infrastructure/postgres"
		if !slices.Contains(g[wiring], owner) || !slices.Contains(g[wiring], adapter) ||
			!slices.Contains(g[root+"app"], wiring) {
			return "Identity must bind the mobile, Staff and Erasure work in PostgreSQL wiring"
		}
	}
	if owner == modules+"moderation" {
		wiring := owner + "/wiring/postgres"
		adapter := owner + "/infrastructure/postgres"
		if !slices.Contains(g[wiring], owner) || !slices.Contains(g[wiring], adapter) ||
			!slices.Contains(g[wiring], adapter+"/staff") || !slices.Contains(g[root+"app"], wiring) {
			return "Moderation must bind the report and Staff work in the PostgreSQL assembly"
		}
	}
	if owner == modules+"notifications" {
		wiring := owner + "/wiring/postgres"
		adapter := owner + "/infrastructure/postgres"
		if !slices.Contains(g[wiring], owner) || !slices.Contains(g[wiring], adapter) ||
			!slices.Contains(g[wiring], adapter+"/staff") || !slices.Contains(g[root+"app"], wiring) {
			return "Notifications must bind the inbox, Staff and worker operations in PostgreSQL wiring"
		}
	}
	if owner == modules+"responders" {
		wiring := owner + "/wiring/postgres"
		adapter := owner + "/infrastructure/postgres"
		if !slices.Contains(g[wiring], owner) || !slices.Contains(g[wiring], adapter) ||
			!slices.Contains(g[wiring], adapter+"/staff") || !slices.Contains(g[root+"app"], wiring) {
			return "Responders must bind profile, review, Staff access and retention in PostgreSQL wiring"
		}
	}
	if owner == modules+"participants" {
		wiring := owner + "/wiring/postgres"
		if !slices.Contains(g[wiring], modules+"responders/wiring/postgres") || !slices.Contains(g[root+"app"], wiring) {
			return "Participants profile assembly must wire Responders and be consumed by the API"
		}
		return ""
	}
	if owner == modules+"rescue" {
		// This incremental context starts at explicit PostgreSQL assembly;
		// its existing business layers still live in the sub-capabilities.
		wiring := owner + "/wiring/postgres"
		for _, dep := range []string{modules + "cases/wiring/postgres", modules + "messaging/wiring/postgres", modules + "media/wiring/postgres"} {
			if !slices.Contains(g[wiring], dep) {
				return "Rescue composition must wire " + dep
			}
		}
		if !slices.Contains(g[root+"app"], wiring) {
			return "API composition must consume the Rescue wiring"
		}
		return ""
	}
	if len(g[owner]) == 0 {
		return "missing composition root"
	}
	subtree := owner + "/"
	app, domain := subtree+"application", subtree+"domain"
	if !g.reaches(owner, app, map[string]bool{}) {
		return "application is not wired"
	}
	// ADR 0010: only this public projection may omit a domain. A query
	// package name alone is not evidence of a stateless read.
	if owner == modules+"publicconfig" {
		query, http := app+"/query", subtree+"transport/http"
		for _, pkg := range []string{query, http} {
			if _, exists := g[pkg]; !exists || !slices.Contains(g[owner], pkg) {
				return "public read must wire " + pkg
			}
		}
		for pkg := range g {
			if strings.HasPrefix(pkg, subtree) && pkg != query && pkg != http && pkg != domain {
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
	const handler = modules + "cases/transport/http"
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
	const query = owner + "/application/query"
	const http = owner + "/transport/http"
	const domain = owner + "/domain"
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
		{"command", dependencies{owner + "/application/command": nil}, false},
		{"repository", dependencies{owner + "/infrastructure/postgres": nil}, false},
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
	const other = modules + "media"
	binding := other + "/wiring/postgres"
	graph := dependencies{other: {other + "/application/query", other + "/transport/http"}, binding: {other, other + "/infrastructure/postgres"}, root + "app": {binding}}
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
		{"transport/http", "import \"github.com/gin-gonic/gin\"", true},
		{"application/query", `import (
			"context"
			geo "` + modules + `geo/contract"
			"` + root + `value"
		)
		type Settings struct{ Regions []value.ID }
		func Load(ctx context.Context, regions geo.EnabledRegions) (Settings, error) {
			ids, err := regions.ListEnabledRegionIDs(ctx)
			return Settings{Regions: ids}, err
		}`, true},
		{"application/query", "import \"github.com/gin-gonic/gin\"", false},
		{"application/query", "import \"" + root + "platform/unitofwork\"", false},
		{"transport/http", "import \"" + root + "platform/unitofwork\"", false},
		{"transport/http", "import \"" + modules + "geo/internal/application/query\"", false},
		{"infrastructure/postgres", "import \"" + root + "platform/unitofwork\"", true},
		{"infrastructure/provider", "import \"github.com/jackc/pgx/v5\"", false},
		{"application/command", "import \"github.com/gin-gonic/gin\"", false},
		{"application/query", "import \"github.com/jackc/pgx/v5/pgxpool\"", false},
		{"domain", "import \"" + modules + "cases/contract\"", false},
		{"domain", "import \"os\"", false},
		{"application", "import \"" + modules + "identity\"", false},
		{"application", "const q=`DELETE FROM cases`", false},
		{"postgres", "import \"github.com/jackc/pgx/v5\"", false},
		{"infrastructure/postgres", "import tag \"github.com/jackc/pgx/v5/pgconn\"\nfunc (r Store) Write() (tag.CommandTag,error)", false},
		{"infrastructure/postgres", "import rows \"" + root + "generated/sqlc\"\nfunc (r Store) Read() ([]rows.Case,error)", false},
		{"transport/http", "import pool \"github.com/jackc/pgx/v5/pgxpool\"\ntype Handler struct{ db *pool.Pool }", false},
		{"application/command", "import \"" + modules + "cases/domain\"", true},
		{"application/query", "import \"" + root + "generated/sqlc\"", false},
		{"application", "import \"" + modules + "identity/contract\"", true},
		{"application", "import \"" + modules + "identity/internal/application\"", false},
		{"application", "import \"" + modules + "cases/infrastructure/postgres\"", false},
		{"domain", "import \"net/http\"", false},
		{"contract", "import \"github.com/jackc/pgx/v5/pgtype\"", false},
		{"infrastructure/postgres", "import db \"github.com/jackc/pgx/v5\"\nfunc (r Store) Get() (db.Rows,error)", false},
		{"infrastructure/postgres", "import db \"github.com/jackc/pgx/v5\"\nfunc (r Store) Get() (Case,error)", true},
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
