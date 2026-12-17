package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"strings"
	"testing"
)

const mobileCasesWiring = "internal/modules/rescue/wiring/postgres/mobile_cases.go"

func matchesRescueMobileCases(source string) bool {
	decl := "package route\n" + caseBatchDeclaration(source, "configureAPI")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "api.go", decl, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	text := func(n ast.Node) string {
		a, b := fset.Position(n.Pos()).Offset, fset.Position(n.End()).Offset
		return decl[a:b]
	}
	count, legacy, valid := 0, 0, 0
	var group, preceding, following token.Pos
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			switch {
			case selector(x.Fun, "cases", "New"):
				legacy++
			case selector(x.Fun, "rescue", "RegisterMobileCases"):
				count++
			case selector(x.Fun, "moderation", "New"):
				preceding = x.Pos()
			case selector(x.Fun, "notifications", "New"):
				following = x.Pos()
			}
		case *ast.IfStmt:
			assign, ok := x.Init.(*ast.AssignStmt)
			if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 || text(assign.Lhs[0]) != "err" || assign.Tok != token.DEFINE {
				return true
			}
			call, ok := assign.Rhs[0].(*ast.CallExpr)
			if !ok || !selector(call.Fun, "rescue", "RegisterMobileCases") || len(call.Args) != 6 ||
				text(x.Cond) != "err != nil" || x.Else != nil || len(x.Body.List) != 1 || text(x.Body.List[0]) != "return err" {
				return true
			}
			matches := true
			for i, want := range []string{"routes", "pool", "identity.ActiveAccount", "geo.Bind", "participants.LockResponderProfile"} {
				matches = matches && text(call.Args[i]) == want
			}
			cfg, ok := call.Args[5].(*ast.CompositeLit)
			if !matches || !ok || !selector(cfg.Type, "cases", "Config") {
				return true
			}
			want := map[string]string{
				"ReportsEnabled": "cfg.ReportsEnabled", "TermsVersion": "identityCfg.TermsVersion",
				"PrivacyVersion": "identityCfg.PrivacyVersion", "UGCRulesVersion": "access.UGCRulesVersion", "CreateKey": "access.CaseKey",
			}
			if len(cfg.Elts) != len(want) {
				return true
			}
			for _, field := range cfg.Elts {
				item, ok := field.(*ast.KeyValueExpr)
				if !ok || want[text(item.Key)] != text(item.Value) {
					return true
				}
				delete(want, text(item.Key))
			}
			valid++
			group = x.Pos()
		}
		return true
	})
	return legacy == 0 && count == 1 && valid == 1 &&
		preceding.IsValid() && following.IsValid() && preceding < group && group < following
}

func TestRescueMobileCasesComposition(t *testing.T) {
	files := os.DirFS("../..")
	source := readSignalGuardFile(t, files, "internal/app/api.go")
	pin := caseBatchFunction{mobileCasesWiring, "RegisterMobileCases", "24da9b1c1decd24b5eec4a00f33a195b4be1f90eff270b748108bd59f144ebd9"}
	if !matchesRescueMobileCases(source) || !caseBatchFunctionMatches(readSignalGuardFile(t, files, pin.path), pin) {
		t.Fatal("configured API must register the existing Cases group once, with the original config and injected bindings")
	}
	for _, tc := range []struct{ before, after string }{
		{"rescue.RegisterMobileCases(routes, pool, identity.ActiveAccount, geo.Bind", "rescue.RegisterMobileCases(routes, pool, identity.ActiveAccount, wrongCoverage"},
		{"participants.LockResponderProfile, cases.Config", "wrongProfileLock, cases.Config"},
		{"TermsVersion: identityCfg.TermsVersion", "TermsVersion: wrongPolicy"},
		{"inbox, err := notifications.New", "cases.New(nil, d, c)\n\tinbox, err := notifications.New"},
	} {
		altered := strings.Replace(source, tc.before, tc.after, 1)
		if altered == source || matchesRescueMobileCases(altered+"\n/*\n"+source+"\n*/") {
			t.Fatalf("changed Cases assembly satisfied route guard: %s", tc.before)
		}
	}
}

// Keep the registered adapter single-use. Resolve local selector names from
// their actual import paths, including aliases and method values.
func mobileCasesConstructionSites(name string, file *ast.File) map[string]int {
	imports := inspectImports(file)
	casesAlias := imports[modules+"cases/wiring/postgres"]
	coreAlias := imports[modules+"cases"]
	rescueAlias := imports[modules+"rescue/wiring/postgres"]
	found := map[string]int{}
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if ok && ((casesAlias != "" && selector(sel, casesAlias, "New")) ||
			(coreAlias != "" && selector(sel, coreAlias, "New")) ||
			(rescueAlias != "" && selector(sel, rescueAlias, "RegisterMobileCases"))) {
			found[name+":"+sel.Sel.Name]++
		}
		return true
	})
	return found
}

func TestRescueMobileCasesConstructionSites(t *testing.T) {
	actual := map[string]int{}
	productionFiles(t, "internal", func(name string, file *ast.File) {
		maps.Copy(actual, mobileCasesConstructionSites(name, file))
	})
	want := map[string]int{"internal/app/api.go:RegisterMobileCases": 1, mobileCasesWiring + ":New": 1, casePostgresWiring + "/module.go:New": 1}
	if !maps.Equal(actual, want) {
		t.Errorf("unexpected mobile Cases registration sites: %v", actual)
	}
}

func TestRescueMobileCasesDetectsAliasedPostgresConstructor(t *testing.T) {
	const source = `package alternate
	import older "` + modules + `cases/wiring/postgres"
	import cases "` + modules + `geo/wiring/postgres"
	var borrowed = older.New
	var unrelated = cases.New
	`
	file, err := parser.ParseFile(token.NewFileSet(), "alternate.go", source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"internal/app/alternate.go:New": 1}
	if got := mobileCasesConstructionSites("internal/app/alternate.go", file); !maps.Equal(got, want) {
		t.Fatalf("selector census skipped an aliased real owner or counted a wrong package: %v", got)
	}
}
