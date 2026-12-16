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
	goFiles(t, dir, false, visit)
}

func goFiles(t *testing.T, dir string, includeTests bool, visit func(string, *ast.File)) {
	t.Helper()
	files := os.DirFS("../..")
	err := fs.WalkDir(files, dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !includeTests && name == "internal/generated" {
			return fs.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || (!includeTests && strings.HasSuffix(name, "_test.go")) {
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

func pureDependency(pkg string) bool {
	return slices.Contains([]string{"bytes", "crypto/hmac", "crypto/sha256", "encoding/hex", "fmt", "encoding/binary", "encoding/json", "errors", "io", "math", "regexp", "slices", "sort", "strconv", "strings", "time", "unicode", "unicode/utf8"}, pkg)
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
