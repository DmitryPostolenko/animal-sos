package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"testing"
)

func settingsViolation(dir string, file *ast.File) bool {
	imports := inspectImports(file)
	for pkg, methods := range map[string][]string{
		"os":                              {"Getenv", "LookupEnv", "Environ", "ExpandEnv"},
		"github.com/jackc/pgx/v5/pgxpool": {"New", "NewWithConfig"},
	} {
		name, ok := imports[pkg]
		if !ok || (pkg == "os" && dir == "internal/platform/config") || (pkg != "os" && dir == "internal/platform/database") {
			continue
		}
		if name == "." {
			return true
		}
		found := false
		ast.Inspect(file, func(n ast.Node) bool {
			for _, method := range methods {
				if expr, ok := n.(*ast.SelectorExpr); ok && selector(expr, name, method) {
					found = true
					return false
				}
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

func TestStartupBoundaries(t *testing.T) {
	productionFiles(t, "internal", func(name string, file *ast.File) {
		if settingsViolation(path.Dir(name), file) {
			t.Errorf("%s: load settings and construct pools in platform", name)
		}
	})
	for _, source := range []string{
		"import env \"os\"\nvar flag=env.LookupEnv",
		"import pool \"github.com/jackc/pgx/v5/pgxpool\"\nvar open=pool.NewWithConfig",
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "fixture.go", "package sample\n"+source, 0)
		if err != nil || !settingsViolation("internal/app", file) {
			t.Fatal("missed startup dependency", err)
		}
	}
}
