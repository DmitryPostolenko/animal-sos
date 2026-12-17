package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"strconv"
	"strings"
	"testing"
)

const (
	shortlistAdapter = casePostgresAdapter + "/staff/case_reader.go"
	awardAdapter     = casePostgresAdapter + "/assignment.go"
	awardSQLSource   = "db/queries/case_assignments.sql"
	awardGenerated   = "internal/generated/sqlc/case_assignments.sql.go"
	shortlistSymbol  = "staffAssignmentShortlistSQL"
	awardHeader      = "-- name: MayClaimCase :one\n"
	shortlistDigest  = "1fc37f950035fcd58a0785d0dd37bf05acd79b673f7343fc3db6c350d853b2f0"
	awardSQLDigest   = "4ab5b878215c8288d3031210b827715232dbb0954280645c308128761253e71c"
)

func assignmentMatchingLiteral(source, symbol string) string {
	file, err := parser.ParseFile(token.NewFileSet(), "matching.go", source, parser.SkipObjectResolution)
	if err != nil {
		return ""
	}
	for _, declaration := range file.Decls {
		group, ok := declaration.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST {
			continue
		}
		for _, spec := range group.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || value.Names[0].Name != symbol || len(value.Values) != 1 {
				continue
			}
			literal, ok := value.Values[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return ""
			}
			text, err := strconv.Unquote(literal.Value)
			if err != nil {
				return ""
			}
			return text
		}
	}
	return ""
}

func countMatchingReadSymbols(name string, file *ast.File, sites map[string]int) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.Ident:
			if x.Name == shortlistSymbol {
				sites[name+":"+shortlistSymbol]++
			}
		case *ast.SelectorExpr:
			if x.Sel.Name == "MayClaimCase" {
				sites[name+":MayClaimCase"]++
			}
		}
		return true
	})
}

// This registry separates two existing operations. It does not police all uses
// of the shared matching view or grant access to private data.
func TestAssignmentMatchingReadRegistration(t *testing.T) {
	files := os.DirFS("../..")
	shortlist := readSignalGuardFile(t, files, shortlistAdapter)
	if raw := assignmentMatchingLiteral(shortlist, shortlistSymbol); signalDigest(raw) != shortlistDigest {
		t.Error("private shortlist registration missing or original SQL changed")
	}

	source := readSignalGuardFile(t, files, awardSQLSource)
	_, after, found := strings.Cut(source, awardHeader)
	statement, _, ended := strings.Cut(after, ";\n")
	if !found || !ended || strings.Count(source, awardHeader) != 1 || signalDigest(statement+";") != awardSQLDigest {
		t.Error("registered award lookup changed")
	}
	if raw := assignmentMatchingLiteral(readSignalGuardFile(t, files, awardGenerated), "mayClaimCase"); signalDigest(raw) != "cea043d6819b41f3b84e13eae96c366f09f30e78392cafce1894e284617107a0" {
		t.Error("generated award SQL changed")
	}
	for _, pin := range []caseBatchFunction{
		{shortlistAdapter, "(r CaseReader) Candidates", "27ca711c53f6fd07dd6828fcda53ef05b929353354fe5b1d73113cdb819b2b40"},
		{awardAdapter, "(s Assignments) Eligible", "8b068fac47a5113d9cf329922273c066fec62aeae7fffeacad640ca145814d0e"},
		{awardGenerated, "(q *Queries) MayClaimCase", "a562068017aa4718cf7b7872c1328c002d08842b5863e7359e99de5d5d394740"},
	} {
		if !caseBatchFunctionMatches(readSignalGuardFile(t, files, pin.path), pin) {
			t.Errorf("assignment matching executor changed: %s %s", pin.path, pin.signature)
		}
	}

	actual := map[string]int{}
	for _, root := range []string{"internal", "cmd"} {
		productionFiles(t, root, func(path string, file *ast.File) {
			countMatchingReadSymbols(path, file, actual)
		})
	}
	want := map[string]int{
		shortlistAdapter + ":" + shortlistSymbol: 2, // declaration and one consumption
		awardAdapter + ":MayClaimCase":           1,
	}
	if !maps.Equal(actual, want) {
		t.Errorf("unexpected assignment matching binding: got %v", actual)
	}
}

func TestAssignmentMatchingRegistrationDetectsOrderingAndOtherUses(t *testing.T) {
	const order = "ORDER BY m.responder_id LIMIT"
	files := os.DirFS("../..")
	source := readSignalGuardFile(t, files, shortlistAdapter)
	changed := strings.Replace(source, order, "ORDER BY m.responder_id DESC LIMIT", 1)
	if changed == source || signalDigest(assignmentMatchingLiteral(changed+"\n/*\n"+source+"\n*/", shortlistSymbol)) == shortlistDigest {
		t.Fatal("changed shortlist order satisfied the registered SQL declaration")
	}
	const another = "package fixture\nvar shortlist = staffAssignmentShortlistSQL\nvar lookup = q.MayClaimCase\n"
	file, err := parser.ParseFile(token.NewFileSet(), "alternate.go", another, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	sites := map[string]int{}
	countMatchingReadSymbols("internal/new/alternate.go", file, sites)
	want := map[string]int{
		"internal/new/alternate.go:" + shortlistSymbol: 1,
		"internal/new/alternate.go:MayClaimCase":       1,
	}
	if !maps.Equal(sites, want) {
		t.Fatalf("unregistered references were not detected: %v", sites)
	}
}
