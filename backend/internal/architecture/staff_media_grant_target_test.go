package architecture

import (
	"go/ast"
	"go/token"
	"maps"
	"strconv"
	"testing"
)

func TestStaffMediaGrantTargetBelongsToMedia(t *testing.T) {
	const digest = "e8b16f6d0b37224d4a9256790efb97616d4b02f462a474163660c74fd46cf490"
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
	want := map[string]int{"internal/modules/media/infrastructure/postgres/staff_grant_target.go": 1}
	if !maps.Equal(actual, want) {
		t.Fatalf("Media must own the existing scoped Staff target SQL: got %v", actual)
	}
}
