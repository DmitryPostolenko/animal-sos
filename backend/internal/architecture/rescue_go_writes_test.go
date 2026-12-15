package architecture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const backendImport = "github.com/DmitryPostolenko/animal-sos/backend"
const generatedQueries = root + "generated/sqlc"

type exportPackage struct {
	ImportPath string
	Dir        string
	Export     string
	GoFiles    []string
}

func productionRescueSites(ctx context.Context, queries map[string]canonicalWrite) (map[writeSite]int, error) {
	return productionBoundedWriteSites(ctx, queries, rescueSQL)
}

type sqlWriteInspector func(string) ([]sqlWrite, string)

func productionBoundedWriteSites(ctx context.Context, queries map[string]canonicalWrite, inspect sqlWriteInspector) (map[writeSite]int, error) {
	// Use real Go export data, including aliases and method selection, rather
	// than matching the selector spelling or guessing a field's receiver.
	cmd := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-deps", "-export",
		"-json=ImportPath,Dir,Export,GoFiles", "./cmd/...", "./internal/...")
	cmd.Dir = "../.."
	source, err := cmd.Output()
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, fmt.Errorf("resolve Go production types: %w: %s", err, exit.Stderr)
		}
		return nil, err
	}
	lookup := map[string]string{}
	var packages []exportPackage
	dec := json.NewDecoder(bytes.NewReader(source))
	for {
		var p exportPackage
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		lookup[p.ImportPath] = p.Export
		if rel, ok := strings.CutPrefix(p.ImportPath, backendImport+"/"); ok &&
			!strings.HasPrefix(rel, "internal/generated/") {
			packages = append(packages, p)
		}
	}
	if len(packages) == 0 || lookup[generatedQueries] == "" {
		return nil, fmt.Errorf("no production packages or generated SQL export data")
	}
	fset := token.NewFileSet()
	check := types.Config{
		Sizes: types.SizesFor("gc", runtime.GOARCH),
		Importer: importer.ForCompiler(fset, "gc", func(importPath string) (io.ReadCloser, error) {
			if name := lookup[importPath]; name != "" {
				return os.Open(name)
			}
			return nil, fmt.Errorf("no Go export file for %s", importPath)
		}),
	}
	out := map[writeSite]int{}
	for _, p := range packages {
		var files []*ast.File
		for _, name := range p.GoFiles {
			full := filepath.Join(p.Dir, name)
			relative := strings.TrimPrefix(p.ImportPath, backendImport+"/") + "/" + name
			body, err := os.ReadFile(full)
			if err != nil {
				return nil, err
			}
			f, err := parser.ParseFile(fset, relative, body, parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			files = append(files, f)
		}
		if len(files) == 0 {
			continue
		}
		found, err := boundedGoWriteSites(&check, fset, p.ImportPath, files, queries, inspect)
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", p.ImportPath, err)
		}
		for site, n := range found {
			out[site] += n
		}
	}
	return out, nil
}

func rescueGoSites(check *types.Config, fset *token.FileSet, importPath string, files []*ast.File, queries map[string]canonicalWrite) (map[writeSite]int, error) {
	return boundedGoWriteSites(check, fset, importPath, files, queries, rescueSQL)
}

func boundedGoWriteSites(check *types.Config, fset *token.FileSet, importPath string, files []*ast.File, queries map[string]canonicalWrite, inspect sqlWriteInspector) (map[writeSite]int, error) {
	info := types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Defs:       map[*ast.Ident]types.Object{},
	}
	if _, err := check.Check(importPath, fset, files, &info); err != nil {
		return nil, err
	}
	sites := map[writeSite]int{}
	for _, file := range files {
		path := fset.Position(file.Pos()).Filename
		for _, decl := range file.Decls {
			scope := "<package>"
			if fn, ok := decl.(*ast.FuncDecl); ok {
				scope = fn.Name.Name
				if recv := info.Defs[fn.Name].(*types.Func).Signature().Recv(); recv != nil {
					scope = types.TypeString(derefGoType(recv.Type()), func(*types.Package) string { return "" }) + "." + scope
				}
			}
			ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
				if constants, ok := n.(*ast.GenDecl); ok && constants.Tok == token.CONST {
					return false // count each constant's use, not its declaration
				}
				expr, ok := n.(ast.Expr)
				if !ok {
					return true
				}
				if sel, ok := expr.(*ast.SelectorExpr); ok {
					if query, ok := queries[sel.Sel.Name]; ok && generatedQueryMethod(info.Selections[sel]) {
						use := "method-reference"
						if call := enclosingGoCall(stack); call != nil && ast.Unparen(call.Fun) == sel {
							use = "call"
						}
						for _, w := range query.writes {
							sites[writeSite{path, scope, query.source, use, w.table, w.verb, query.hash}]++
						}
					}
				}
				if value := info.Types[expr].Value; value != nil && value.Kind() == constant.String {
					writes, hash := inspect(constant.StringVal(value))
					if len(writes) > 0 {
						use := inlineSQLUse(expr, enclosingGoCall(stack))
						for _, w := range writes {
							sites[writeSite{path, scope, "inline", use, w.table, w.verb, hash}]++
						}
					}
					return false // already checked the folded expression
				}
				return true
			})
		}
	}
	return sites, nil
}

// A debt entry authorizes the direct use, not extracting a mutable SQL
// variable or generated method value and invoking it elsewhere in the scope.
func enclosingGoCall(stack []ast.Node) *ast.CallExpr {
	for i := len(stack) - 1; i >= 0; i-- {
		if _, parens := stack[i].(*ast.ParenExpr); parens {
			continue
		}
		call, _ := stack[i].(*ast.CallExpr)
		return call
	}
	return nil
}

func inlineSQLUse(expr ast.Expr, call *ast.CallExpr) string {
	if call != nil {
		for _, arg := range call.Args {
			if ast.Unparen(arg) != ast.Unparen(expr) {
				continue
			}
			switch fn := ast.Unparen(call.Fun).(type) {
			case *ast.Ident:
				return "argument:" + fn.Name
			case *ast.SelectorExpr:
				return "argument:" + fn.Sel.Name
			default:
				return "argument"
			}
		}
	}
	return "string-expression"
}

func generatedQueryMethod(sel *types.Selection) bool {
	if sel == nil {
		return false
	}
	fn, ok := sel.Obj().(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != generatedQueries {
		return false
	}
	recv := fn.Signature().Recv()
	if recv == nil {
		return false
	}
	named, ok := derefGoType(recv.Type()).(*types.Named)
	return ok && named.Obj().Name() == "Queries"
}

func derefGoType(t types.Type) types.Type {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		return types.Unalias(p.Elem())
	}
	return types.Unalias(t)
}
