package app

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type operationMap struct {
	routes     map[string]string
	operations map[string]bool
	tests      map[string]bool
	retention  map[string]bool
}

func readMap(t *testing.T) operationMap {
	t.Helper()
	data, err := os.ReadFile("../../../docs/backend-operation-map.md")
	if err != nil {
		t.Fatal(err)
	}
	result, err := parseMap(string(data))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func parseMap(text string) (operationMap, error) {
	m := operationMap{routes: map[string]string{}, operations: map[string]bool{}, tests: map[string]bool{}, retention: map[string]bool{}}
	owner := ""
	for _, line := range strings.Split(text, "\n") {
		if name, found := strings.CutPrefix(line, "## "); found {
			owner = strings.ToLower(strings.ReplaceAll(name, " ", ""))
			if owner == "publicconfiguration" {
				owner = "publicconfig"
			}
			continue
		}
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Operation |") || strings.HasPrefix(line, "| Worker binding |") {
			continue
		}
		fields := strings.Split(strings.Trim(line, "| "), " | ")
		if owner == "scheduledretention" && len(fields) == 2 {
			if m.retention[fields[0]] {
				return m, fmt.Errorf("duplicate sweep step %s", fields[0])
			}
			m.retention[fields[0]] = true
			continue
		}
		if owner == "" || len(fields) != 3 || !strings.HasPrefix(fields[2], "Test") {
			return m, fmt.Errorf("incomplete operation row %s", line)
		}
		label := fields[0]
		if strings.Contains(label, " /") {
			if m.routes[label] != "" {
				return m, fmt.Errorf("duplicate route %s", label)
			}
			m.routes[label] = owner
		}
		m.operations[owner+"."+fields[1]] = true
		for _, name := range strings.Split(fields[2], ", ") {
			m.tests[owner+"."+name] = true
		}
	}
	if len(m.routes) == 0 {
		return m, fmt.Errorf("no registered operations")
	}
	return m, nil
}

func TestInvalidOperationRows(t *testing.T) {
	row := "| GET /cases | query.Search.List | TestPublicSearch |\n"
	for _, body := range []string{"", row + row, strings.Replace(row, "TestPublicSearch", "", 1)} {
		if _, err := parseMap("## Cases\n" + body); err == nil {
			t.Fatal("incomplete inventory accepted")
		}
	}
}

// Public entry points accept context first. Include nested operations, even
// if the only caller is a worker, an operator action or another command.
func applicationName(fn *ast.FuncDecl) string {
	if !fn.Name.IsExported() || fn.Type.Params.NumFields() == 0 {
		return ""
	}
	arg, ok := fn.Type.Params.List[0].Type.(*ast.SelectorExpr)
	if !ok || arg.Sel.Name != "Context" {
		return ""
	}
	if fn.Recv == nil {
		return fn.Name.Name
	}
	receiver := fn.Recv.List[0].Type
	if ptr, ok := receiver.(*ast.StarExpr); ok {
		receiver = ptr.X
	}
	switch generic := receiver.(type) {
	case *ast.IndexExpr:
		receiver = generic.X
	case *ast.IndexListExpr:
		receiver = generic.X
	}
	name, ok := receiver.(*ast.Ident)
	if !ok || !name.IsExported() {
		return ""
	}
	return name.Name + "." + fn.Name.Name
}

func independentTest(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Type.Params.NumFields() != 1 || fn.Type.Results != nil || len(fn.Body.List) == 0 {
		return false
	}
	ptr, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	arg, ok := ptr.X.(*ast.SelectorExpr)
	return ok && arg.Sel.Name == "T"
}

func isApplicationPath(suffix string) bool {
	return strings.HasPrefix(strings.TrimPrefix(suffix, "internal/"), "application/")
}

func TestApplicationPathInventory(t *testing.T) {
	for input, want := range map[string]bool{
		"application/query/settings.go":                   true,
		"internal/application/query/settings.go":          true,
		"infrastructure/postgres/application/settings.go": false,
		"internal/internal/application/query/settings.go": false,
	} {
		if got := isApplicationPath(input); got != want {
			t.Errorf("%s: classified %t, want %t", input, got, want)
		}
	}
}

func TestApplicationInventory(t *testing.T) {
	m := readMap(t)
	observed := observedFunctions(t)
	count := 0
	err := fs.WalkDir(os.DirFS("../modules"), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		owner, suffix, _ := strings.Cut(path, "/")
		if entry.IsDir() || !isApplicationPath(suffix) || !strings.HasSuffix(path, ".go") {
			return nil
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, "../modules/"+path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if strings.HasSuffix(path, "_test.go") {
				if independentTest(fn) {
					delete(m.tests, owner+"."+fn.Name.Name)
				}
				continue
			}
			name := applicationName(fn)
			if name == "" {
				continue
			}
			key := owner + "." + filepath.Base(filepath.Dir(path)) + "." + name
			if !m.operations[key] {
				t.Errorf("missing use case %s", key)
			}
			delete(m.operations, key)
			count++
			if observed != nil {
				location := fmt.Sprintf("%s:%d", path, set.Position(fn.Pos()).Line)
				if !observed[location] {
					t.Errorf("%s not exercised by independent application tests at %s", key, location)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name := range m.operations {
		t.Errorf("unknown use case %s", name)
	}
	for name := range m.tests {
		t.Errorf("missing independent test %s", name)
	}
	t.Logf("%d routes, %d application entry points", len(m.routes), count)
}

// Docker lint collects coverage across application packages only. Regular
// unit tests still verify the map and source names without a profile.
func observedFunctions(t *testing.T) map[string]bool {
	t.Helper()
	path := os.Getenv("APPLICATION_COVERAGE")
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	observed := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		_, location, ok := strings.Cut(fields[0], "/internal/modules/")
		if ok && fields[2] != "0.0%" {
			observed[strings.TrimSuffix(location, ":")] = true
		}
	}
	return observed
}

func TestRetentionInventory(t *testing.T) {
	m := readMap(t)
	f, err := parser.ParseFile(token.NewFileSet(), "worker.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		literal, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		kind, ok := literal.Type.(*ast.SelectorExpr)
		if !ok || kind.Sel.Name != "Sweep" {
			return true
		}
		for _, step := range literal.Elts {
			ast.Inspect(step, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					t.Error("unnamed sweep operation")
					return false
				}
				name := fmt.Sprintf("%s.%s", sel.X, sel.Sel.Name)
				if !m.retention[name] {
					t.Errorf("unmapped sweep step %s", name)
				}
				delete(m.retention, name)
				return false
			})
		}
		return false
	})
	for name := range m.retention {
		t.Errorf("missing sweep step %s", name)
	}
}
