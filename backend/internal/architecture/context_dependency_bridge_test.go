package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

const rescueConversations = "internal/modules/rescue/wiring/postgres"

type contextBridgeEdge struct {
	from, to, kind string
}

// Track direct production imports between existing capability packages, plus
// application assembly. This is a migration baseline, not ownership proof.
func contextBridgeEdges(from string, file *ast.File) []contextBridgeEdge {
	app := from == "internal/app" || strings.HasPrefix(from, "internal/app/")
	const capability = "internal/modules/"
	if !app && !strings.HasPrefix(from, capability) {
		return nil
	}
	source, _, _ := strings.Cut(strings.TrimPrefix(from, capability), "/")
	var result []contextBridgeEdge
	for pkg := range inspectImports(file) {
		target, sub, ok := strings.Cut(strings.TrimPrefix(pkg, modules), "/")
		if !strings.HasPrefix(pkg, modules) || (!app && target == source) {
			continue
		}
		to := capability + target
		if ok {
			to += "/" + sub
		}
		kind := "unregistered concrete coupling"
		switch {
		case sub == "contract":
			kind = "contract"
		case app:
			kind = "app assembly"
		case from == rescueConversations && (target == "cases" && sub == "" || (target == "messaging" || target == "media") && sub == "wiring/postgres"):
			kind = "Rescue assembly"
		case from == "internal/modules/participants/wiring/postgres" && target == "responders" && sub == "wiring/postgres":
			kind = "Participants assembly"
		}
		result = append(result, contextBridgeEdge{from, to, kind})
	}
	return result
}

func readContextBridgeLedger(contents string) (map[contextBridgeEdge]bool, []string) {
	edges := map[contextBridgeEdge]bool{}
	var errors []string
	active := false
	for _, line := range strings.Split(contents, "\n") {
		switch line {
		case "<!-- context-edges:start -->":
			active = true
		case "<!-- context-edges:end -->":
			active = false
		default:
			if !active || !strings.HasPrefix(line, "| `") {
				continue
			}
			cells := strings.Split(strings.Trim(line, "|"), "|")
			if len(cells) != 3 {
				errors = append(errors, "malformed context edge: "+line)
				continue
			}
			edge := contextBridgeEdge{
				strings.Trim(strings.TrimSpace(cells[0]), "`"),
				strings.Trim(strings.TrimSpace(cells[1]), "`"),
				strings.TrimSpace(cells[2]),
			}
			if edges[edge] || (edge.kind != "contract" && edge.kind != "app assembly" && edge.kind != "Rescue assembly" && edge.kind != "Participants assembly") {
				errors = append(errors, "duplicate or unapproved context edge: "+line)
			}
			edges[edge] = true
		}
	}
	return edges, errors
}

func contextBridgeDrift(actual, known map[contextBridgeEdge]bool) []string {
	var issues []string
	for edge := range actual {
		if !known[edge] {
			issues = append(issues, "new "+edge.kind+": "+edge.from+" -> "+edge.to)
		}
	}
	for edge := range known {
		if !actual[edge] {
			issues = append(issues, "stale "+edge.kind+": "+edge.from+" -> "+edge.to)
		}
	}
	slices.Sort(issues)
	return issues
}

func TestContextBridgeDependencyBaseline(t *testing.T) {
	data, err := os.ReadFile("testdata/context-dependencies.md")
	if err != nil {
		t.Fatal(err)
	}
	known, problems := readContextBridgeLedger(string(data))
	actual := map[contextBridgeEdge]bool{}
	productionFiles(t, "internal", func(source string, file *ast.File) {
		for _, edge := range contextBridgeEdges(path.Dir(source), file) {
			actual[edge] = true
		}
	})
	for _, issue := range append(problems, contextBridgeDrift(actual, known)...) {
		t.Error(issue)
	}
	t.Logf("direct cross-capability/app import edges: %d", len(actual))
}

func TestContextBridgeRejectsNewConcreteAndStaleEdges(t *testing.T) {
	source := `package test; import "` + modules + `cases/internal/infrastructure/postgres"`
	file, err := parser.ParseFile(token.NewFileSet(), "fixture.go", source, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	removed := contextBridgeEdge{"internal/modules/messaging/wiring/postgres", "internal/modules/cases/contract", "contract"}
	edges := contextBridgeEdges(rescueConversations, file)
	if len(edges) != 1 || edges[0].kind != "unregistered concrete coupling" ||
		len(contextBridgeDrift(map[contextBridgeEdge]bool{edges[0]: true}, map[contextBridgeEdge]bool{removed: true})) != 2 {
		t.Fatal("context bridge missed a foreign adapter or stale registered contract")
	}
	_, issues := readContextBridgeLedger("<!-- context-edges:start -->\n| `x` | `y` | unregistered concrete coupling |\n<!-- context-edges:end -->")
	if len(issues) != 1 {
		t.Fatal("ledger authorized an unapproved concrete coupling")
	}
}

func matchesRescueConversationCall(source string) bool {
	decl := "package route\n" + caseBatchDeclaration(source, "configureAPI")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "api.go", decl, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	count, matches := 0, 0
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if selector(call.Fun, "messaging", "New") {
			count++
		}
		if !selector(call.Fun, "rescue", "NewConversations") {
			return true
		}
		count++
		want := []string{"pool", "identity.ActiveAccount", "cfg.ReportsEnabled", "access.CaseKey", "access.StaffKey"}
		if len(call.Args) != len(want) {
			return true
		}
		for i, arg := range call.Args {
			a, b := fset.Position(arg.Pos()).Offset, fset.Position(arg.End()).Offset
			if decl[a:b] != want[i] {
				return true
			}
		}
		matches++
		return true
	})
	return count == 1 && matches == 1
}

func TestRescueConversationComposition(t *testing.T) {
	files := os.DirFS("../..")
	const api = "internal/app/api.go"
	source := readSignalGuardFile(t, files, api)
	pin := caseBatchFunction{rescueConversations + "/conversations.go", "NewConversations", "56c6dcfc491cfb0d94ca2be9a5754a86e05875340d8eef6518f46a3e85106559"}
	if !matchesRescueConversationCall(source) || !caseBatchFunctionMatches(readSignalGuardFile(t, files, pin.path), pin) {
		t.Fatal("configured API must bind exactly the original conversation constructor and Case lock through Rescue")
	}
	altered := strings.Replace(source, "rescue.NewConversations(pool, identity.ActiveAccount", "rescue.NewConversations(pool, wrongAccount", 1)
	if altered == source || matchesRescueConversationCall(altered+"\n/*\n"+source+"\n*/") {
		t.Fatal("wrong account binder or decoy comment satisfied Rescue assembly")
	}
}

// The app may import the PostgreSQL entry point to bind moderation and erasure,
// but may not construct a second chat instance or bypass the Rescue lock.
func conversationConstructors(file *ast.File) map[string]int {
	imports := inspectImports(file)
	out := map[string]int{}
	for pkg, method := range map[string]string{
		modules + "messaging":                 "New",
		modules + "messaging/wiring/postgres": "New",
		modules + "rescue/wiring/postgres":    "NewConversations",
	} {
		alias, ok := imports[pkg]
		if !ok {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && selector(sel, alias, method) {
				out[pkg]++
			}
			return true
		})
	}
	return out
}

func TestConversationConstructionSites(t *testing.T) {
	actual := map[string]int{}
	productionFiles(t, "internal", func(name string, file *ast.File) {
		for pkg, count := range conversationConstructors(file) {
			actual[name+" -> "+pkg] = count
		}
	})
	want := map[string]int{
		"internal/app/api.go -> " + modules + "rescue/wiring/postgres":                        1,
		rescueConversations + "/conversations.go -> " + modules + "messaging/wiring/postgres": 1,
		"internal/modules/messaging/wiring/postgres/module.go -> " + modules + "messaging":    1,
	}
	if !maps.Equal(actual, want) {
		t.Fatalf("unexpected conversation constructors: %v", actual)
	}
	const source = `package other
	import alternate "` + modules + `messaging/wiring/postgres"
	import messaging "` + modules + `geo/wiring/postgres"
	var bypass = alternate.New
	var unrelated = messaging.New`
	file, err := parser.ParseFile(token.NewFileSet(), "alternate.go", source, parser.SkipObjectResolution)
	if err != nil || !maps.Equal(conversationConstructors(file), map[string]int{modules + "messaging/wiring/postgres": 1}) {
		t.Fatalf("missed aliased construction or misidentified the owner: %v", err)
	}
}
