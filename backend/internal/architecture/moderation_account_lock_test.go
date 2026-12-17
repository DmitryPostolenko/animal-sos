package architecture

import (
	"go/ast"
	"go/token"
	"maps"
	"strconv"
	"testing"
)

func TestModerationAccountLockBelongsToIdentity(t *testing.T) {
	const digest = "4275b0d11c7d055179d0f0827ad4e5eb93db768d567ae3e54ccc8e8b880be5f2"
	actual := map[string]int{}
	productionFiles(t, "internal", func(path string, file *ast.File) {
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if ok && literal.Kind == token.STRING {
				if statement, err := strconv.Unquote(literal.Value); err == nil && signalDigest(statement) == digest {
					actual[path]++
				}
			}
			return true
		})
	})
	want := map[string]int{"internal/modules/identity/infrastructure/postgres/staff_status.go": 1}
	if !maps.Equal(actual, want) {
		t.Fatalf("Identity must own the existing scoped Staff account lock SQL: got %v", actual)
	}
}
