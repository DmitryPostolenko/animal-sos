package architecture

import (
	"go/ast"
	"maps"
	"path/filepath"
	"testing"
)

const responseDeadlineAdapter = "cases/internal/infrastructure/postgres/response_deadline.go"

// This scoped census locks these response call chains across Cases and notifications. It
// counts references as well as calls, deliberately rejecting a same-named
// alternative in those two production packages. It is not a database read guard.
func TestRescueResponsePaths(t *testing.T) {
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
				case "EvaluateCaseResponseDeadline", "HasResponseCandidates", "ReadResponseCandidates", "DeliverDispatchNotifications":
					got[rel+":"+sel.Sel.Name]++
				case "EvaluateResponseDeadline", "RecordEmptyDispatch":
					if commandAlias != "" && selector(sel, commandAlias, sel.Sel.Name) {
						got[rel+":"+sel.Sel.Name+":command"]++
					} else if sel.Sel.Name == "RecordEmptyDispatch" {
						got[rel+":"+sel.Sel.Name]++
					}
				}
				return true
			})
		})
	}
	want := map[string]int{
		"notifications/internal/application/job/outbox.go:EvaluateCaseResponseDeadline":           1,
		responseDeadlineAdapter + ":EvaluateResponseDeadline:command":                             1,
		responseDeadlineAdapter + ":HasResponseCandidates":                                        1,
		"cases/internal/application/command/response_deadline.go:ReadResponseCandidates":          1,
		"notifications/internal/application/job/response.go:RecordEmptyDispatch":                  1,
		"notifications/internal/infrastructure/postgres/response.go:DeliverDispatchNotifications": 1,
		"cases/internal/infrastructure/postgres/empty_dispatch.go:RecordEmptyDispatch:command":    1,
	}
	if !maps.Equal(got, want) {
		t.Fatalf("response decisions and the original Delivery candidate statement must use the expected transaction path: got %v, want %v", got, want)
	}
}
