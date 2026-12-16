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

const participantProfilesWiring = "internal/modules/participants/wiring/postgres/responder_profiles.go"

func matchesParticipantProfilesBinding(source string) bool {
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
	count, valid, validStaff, mounts, validMount := 0, 0, 0, 0, 0
	var auth, constructor, staff, beforeMount, mount, afterMount token.Pos
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if len(x.Lhs) != 2 || len(x.Rhs) != 1 || x.Tok != token.DEFINE ||
				text(x.Lhs[0]) != "volunteers" || text(x.Lhs[1]) != "registerResponderProfiles" {
				return true
			}
			call, ok := x.Rhs[0].(*ast.CallExpr)
			want := []string{"pool", "identity.ActiveAccount", "geo.AreaCheck", "cases.Bind", "notifications.ResponderDecisionNotices", "access.CaseKey"}
			if !ok || !selector(call.Fun, "participants", "NewResponderProfiles") || len(call.Args) != len(want) {
				return true
			}
			for i, arg := range call.Args {
				if text(arg) != want[i] {
					return true
				}
			}
			valid++
			constructor = x.Pos()
		case *ast.CallExpr:
			switch {
			case selector(x.Fun, "participants", "NewResponderProfiles"):
				count++
			case selector(x.Fun, "auth", "Register"):
				auth = x.Pos()
			case selector(x.Fun, "staff", "New"):
				staff = x.Pos()
			case selector(x.Fun, "geo", "New"):
				beforeMount = x.Pos()
			case selector(x.Fun, "moderation", "New"):
				afterMount = x.Pos()
			case text(x.Fun) == "registerResponderProfiles":
				mounts++
				if len(x.Args) == 1 && text(x.Args[0]) == "routes" {
					validMount++
					mount = x.Pos()
				}
			}
		case *ast.KeyValueExpr:
			if text(x.Key) == "Verification" && text(x.Value) == "volunteers.Bind" {
				validStaff++
			}
		}
		return true
	})
	return count == 1 && valid == 1 && validStaff == 1 && mounts == 1 && validMount == 1 &&
		auth.IsValid() && auth < constructor && constructor < staff && staff < beforeMount && beforeMount < mount && mount < afterMount
}

func TestParticipantProfilesComposition(t *testing.T) {
	files := os.DirFS("../..")
	source := readSignalGuardFile(t, files, "internal/app/api.go")
	pin := caseBatchFunction{participantProfilesWiring, "NewResponderProfiles", "9d55a2da00ea1d43b1433b7d1c88e1bac56bf8c5f8d03efaa0f1b9fc94da71f0"}
	if !matchesParticipantProfilesBinding(source) || !caseBatchFunctionMatches(readSignalGuardFile(t, files, pin.path), pin) {
		t.Fatal("configured API must construct one Participants module and preserve its two method bindings and their order")
	}
	for _, tc := range []struct{ before, after string }{
		{"identity.ActiveAccount, geo.AreaCheck,", "identity.ActiveAccount, wrongArea,"},
		{"Verification: volunteers.Bind", "Verification: wrongStaffVerification"},
		{"registerResponderProfiles(routes)", "registerResponderProfiles(routes)\n\tregisterResponderProfiles(otherRoutes)"},
	} {
		altered := strings.Replace(source, tc.before, tc.after, 1)
		if altered == source || matchesParticipantProfilesBinding(altered+"\n/*\n"+source+"\n*/") {
			t.Fatalf("changed Responders assembly satisfied the binding: %s", tc.before)
		}
	}
}

func participantProfileSites(name string, file *ast.File) map[string]int {
	imports := inspectImports(file)
	responders := imports[modules+"responders"]
	respondersWiring := imports[modules+"responders/wiring/postgres"]
	participants := imports[modules+"participants/wiring/postgres"]
	found := map[string]int{}
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if ok && ((responders != "" && selector(sel, responders, "New")) ||
			(respondersWiring != "" && selector(sel, respondersWiring, "New")) ||
			(participants != "" && selector(sel, participants, "NewResponderProfiles"))) {
			found[name+":"+sel.Sel.Name]++
		}
		return true
	})
	return found
}

func TestParticipantProfilesConstructionSites(t *testing.T) {
	actual := map[string]int{}
	productionFiles(t, "internal", func(name string, file *ast.File) {
		maps.Copy(actual, participantProfileSites(name, file))
	})
	want := map[string]int{
		"internal/app/api.go:NewResponderProfiles":                  1,
		participantProfilesWiring + ":New":                          1,
		"internal/modules/responders/wiring/postgres/module.go:New": 1,
	}
	if !maps.Equal(actual, want) {
		t.Errorf("unexpected Participants construction sites: %v", actual)
	}
}

func TestParticipantProfilesDetectsAliasedConstructor(t *testing.T) {
	const source = `package alternate
	import driver "` + modules + `responders/wiring/postgres"
	import portable "` + modules + `responders"
	import responders "` + modules + `geo/wiring/postgres"
	var borrowed = driver.New
	var base = portable.New
	var wrong = responders.New
	`
	file, err := parser.ParseFile(token.NewFileSet(), "alternate.go", source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"internal/app/alternate.go:New": 2}
	if got := participantProfileSites("internal/app/alternate.go", file); !maps.Equal(got, want) {
		t.Fatalf("selector census skipped an aliased owner or counted a wrong package: %v", got)
	}
}
