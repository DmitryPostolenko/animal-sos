package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const root = "github.com/DmitryPostolenko/animal-sos/backend/internal/"

func productionFiles(t *testing.T, dir string, visit func(string, *ast.File)) {
	t.Helper()
	files := os.DirFS("../..")
	err := fs.WalkDir(files, dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "internal/generated" {
			return fs.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		source, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		visit(name, file)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func selector(expr ast.Expr, pkg, method string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg && sel.Sel.Name == method
}

func entrypoint(file *ast.File, runner string) bool {
	var body *ast.BlockStmt
	for _, decl := range file.Decls {
		if decl, ok := decl.(*ast.GenDecl); ok && decl.Tok == token.IMPORT {
			continue
		}
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "main" || body != nil {
			return false
		}
		body = fn.Body
	}
	if body == nil || len(body.List) != 1 || len(file.Imports) != 2 {
		return false
	}
	for _, i := range file.Imports {
		p, _ := strconv.Unquote(i.Path.Value)
		if i.Name != nil || (p != "os" && p != root+"app") {
			return false
		}
	}
	stmt, ok := body.List[0].(*ast.ExprStmt)
	if !ok {
		return false
	}
	exit, ok := stmt.X.(*ast.CallExpr)
	if !ok || len(exit.Args) != 1 || !selector(exit.Fun, "os", "Exit") {
		return false
	}
	run, ok := exit.Args[0].(*ast.CallExpr)
	if !ok || len(run.Args) == 0 || !selector(run.Fun, "app", runner) {
		return false
	}
	for _, arg := range run.Args {
		if selector(arg, "os", "Stderr") || selector(arg, "os", "Stdout") {
			continue
		}
		args, ok := arg.(*ast.SliceExpr)
		if !ok || !selector(args.X, "os", "Args") || args.High != nil || args.Max != nil {
			return false
		}
		start, ok := args.Low.(*ast.BasicLit)
		if !ok || start.Value != "1" {
			return false
		}
	}
	return true
}

func TestCommandPackagesOnlyDelegate(t *testing.T) {
	runners := map[string]string{"api": "RunAPI", "worker": "RunWorker", "admin-bootstrap": "RunAdminBootstrap", "media-worker": "RunMediaWorker", "media-upload": "RunMediaUpload"}
	productionFiles(t, "cmd", func(name string, file *ast.File) {
		dir := strings.TrimPrefix(path.Dir(name), "cmd/")
		runner, ok := runners[dir]
		if !ok || path.Base(name) != "main.go" || !entrypoint(file, runner) {
			t.Errorf("%s: move process logic to app and delegate to the registered runner", name)
			return
		}
		delete(runners, dir)
	})
	if len(runners) > 0 {
		t.Errorf("missing entry points: %v", runners)
	}
}

var sqlStatement = regexp.MustCompile("(?i)^\\s*(SELECT\\s|INSERT\\s+INTO\\s|UPDATE\\s+[a-z_.]+\\s+SET\\s|DELETE\\s+FROM\\s|WITH\\s+[a-z_]+\\s+AS\\s*\\(|SET\\s+LOCAL\\s)")

func checkFile(name string, file *ast.File) string {
	dir := path.Dir(name)
	parts := strings.Split(dir, "/")
	inner := len(parts) >= 4 && parts[2] == "internal" && (parts[3] == "application" || parts[3] == "domain")
	var transport, database bool
	for _, i := range file.Imports {
		p, _ := strconv.Unquote(i.Path.Value)
		if inner && !pureDependency(parts[1], parts[3], p) {
			return "inner layer depends on " + p
		}
		if p == "github.com/gin-gonic/gin" {
			transport = true
		}
		if p == "database/sql" || p == root+"generated/sqlc" || p == root+"platform/dbtx" || strings.HasSuffix(p, "/internal/postgres") ||
			(strings.HasPrefix(p, "github.com/jackc/pgx/") && !strings.HasSuffix(p, "/pgtype")) {
			database = true
		}
	}
	if database && dir != "internal/app" {
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && selector(sel, "http", "Request") {
				transport = true
			}
			return !transport
		})
		if transport {
			return "HTTP and persistence in one file"
		}
	}
	if strings.HasSuffix(dir, "/internal/postgres") || strings.HasSuffix(dir, "/internal/infrastructure/postgres") || strings.Contains(dir, "/internal/infrastructure/postgres/") || dir == "internal/platform/dbtx" {
		return ""
	}
	var violation string
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if ok && lit.Kind == token.STRING {
			value, _ := strconv.Unquote(lit.Value)
			if sqlStatement.MatchString(value) {
				violation = "move SQL to the private PostgreSQL adapter or sqlc"
			}
		}
		return violation == ""
	})
	return violation
}

func pureDependency(module, layer, pkg string) bool {
	if layer == "application" && (pkg == "context" || pkg == root+module+"/internal/domain") {
		return true
	}
	return slices.Contains([]string{"bytes", "crypto/hmac", "crypto/sha256", "encoding/hex", "fmt", "encoding/binary", "encoding/json", "errors", "io", "math", "regexp", "slices", "sort", "strconv", "strings", "time", "unicode", "unicode/utf8"}, pkg)
}

func TestModuleBoundaries(t *testing.T) {
	used := make(map[string]bool)
	productionFiles(t, "internal", func(name string, file *ast.File) {
		if violation := checkFile(name, file); violation != "" {
			t.Errorf("%s: %s", name, violation)
		}
		if dir := path.Dir(name); strings.Count(dir, "/") == 1 || strings.HasSuffix(dir, "/internal/application") || strings.HasPrefix(dir, "internal/modules/") {
			for _, i := range file.Imports {
				p, _ := strconv.Unquote(i.Path.Value)
				used[p] = true
			}
		}
	})
	targets := []string{modules + "cases", modules + "staff", modules + "deletion", modules + "moderation", modules + "notifications", modules + "media", modules + "messaging", modules + "identity", modules + "responders", modules + "geo", modules + "publicconfig"}
	for module := range migration {
		targets = append(targets, root+module)
	}
	for _, module := range targets {
		for _, layer := range []string{"domain", "application"} {
			target := module + "/internal/" + layer
			found := false
			for imported := range used {
				if imported == target || strings.HasPrefix(imported, target+"/") {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: missing integration of %s", module, layer)
			}
		}
	}
}

func TestBoundaryViolations(t *testing.T) {
	for name, source := range map[string]string{
		"internal/geo/internal/domain/raw.go":      "import \"net/http\"",
		"internal/geo/internal/application/raw.go": "import \"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain\"",
		"internal/geo/read.go":                     "const query = \" SELECT id FROM cases\"",
		"internal/geo/http.go":                     "import (\"github.com/gin-gonic/gin\"\n \"github.com/jackc/pgx/v5\")",
	} {
		file, err := parser.ParseFile(token.NewFileSet(), name, "package example\n"+source, 0)
		if err != nil {
			t.Fatal(err)
		}
		if checkFile(name, file) == "" {
			t.Errorf("accepted invalid %s", name)
		}
	}
}

func TestCommandRejectsExtraWork(t *testing.T) {
	const source = `package main
import (
 "os"
 "github.com/DmitryPostolenko/animal-sos/backend/internal/app"
)
func main(){start(); os.Exit(app.RunAPI(os.Args[1:]))}
`
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	if entrypoint(file, "RunAPI") {
		t.Fatal("accepted setup logic in main")
	}
}
