package architecture

import (
	"go/ast"
	"maps"
	"testing"
)

func TestClaimProfileRowLockBelongsToResponders(t *testing.T) {
	lockSites := map[string]int{}
	productionFiles(t, "internal", func(name string, file *ast.File) {
		ast.Inspect(file, func(node ast.Node) bool {
			if call, ok := node.(*ast.SelectorExpr); ok && call.Sel.Name == "LockResponderProfileStatus" {
				lockSites[name]++
			}
			return true
		})
	})
	want := map[string]int{"internal/modules/responders/infrastructure/postgres/profile.go": 1}
	if !maps.Equal(lockSites, want) {
		t.Fatalf("the responder profile row lock belongs to Responders only: got %v", lockSites)
	}
}
