package architecture

import (
	"go/ast"
	"maps"
	"path/filepath"
	"testing"
)

const responseDeadlineAdapter = "cases/internal/infrastructure/postgres/response_deadline.go"

// This scoped census locks one call chain across Cases and notifications. It
// counts references as well as calls, deliberately rejecting a same-named
// alternative in those two production packages. It is not a database read guard.
func TestRescueResponseDeadlinePath(t *testing.T) {
	got := map[string]int{}
	for _, owner := range []string{"cases", "notifications"} {
		productionFiles(t, "internal/modules/"+owner, func(name string, file *ast.File) {
			rel, err := filepath.Rel("internal/modules", name)
			if err != nil {
				t.Fatal(err)
			}
			commandAlias := inspectImports(file)[modules+"cases/internal/application/command"]
			ast.Inspect(file, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch sel.Sel.Name {
				case "EvaluateCaseResponseDeadline", "HasResponseCandidates", "ReadResponseCandidates":
					got[rel+":"+sel.Sel.Name]++
				case "EvaluateResponseDeadline":
					if commandAlias != "" && selector(sel, commandAlias, sel.Sel.Name) {
						got[rel+":"+sel.Sel.Name]++
					}
				}
				return true
			})
		})
	}
	want := map[string]int{
		"notifications/internal/application/job/outbox.go:EvaluateCaseResponseDeadline":  1,
		responseDeadlineAdapter + ":EvaluateResponseDeadline":                            1,
		responseDeadlineAdapter + ":HasResponseCandidates":                               1,
		"cases/internal/application/command/response_deadline.go:ReadResponseCandidates": 1,
	}
	if !maps.Equal(got, want) {
		t.Fatalf("deadline and candidate read must follow only the existing Cases outbox transaction: got %v, want %v", got, want)
	}
}
