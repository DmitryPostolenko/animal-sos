package architecture

import (
	"go/ast"
	"go/token"
	"maps"
	"strconv"
	"testing"
)

func TestModerationContentLocksBelongToTheirOwners(t *testing.T) {
	const mediaLock = "dfda69befbc9903b0d4976009c4d51c79f6bf1be1da45433ba782e27b5e926cf"
	const messageLock = "e84917a7b6730febe4de902fb79da627f5b4df7aefdc310ca1a23eec0531344f"
	actual := map[string]int{}
	productionFiles(t, "internal", func(path string, file *ast.File) {
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if ok && literal.Kind == token.STRING {
				if statement, err := strconv.Unquote(literal.Value); err == nil {
					digest := signalDigest(statement)
					if digest == mediaLock || digest == messageLock {
						actual[path+":"+digest]++
					}
				}
			}
			return true
		})
	})
	want := map[string]int{
		"internal/modules/media/infrastructure/postgres/moderation.go:" + mediaLock:             1,
		"internal/modules/messaging/infrastructure/postgres/staff_moderation.go:" + messageLock: 1,
	}
	if !maps.Equal(actual, want) {
		t.Fatalf("Media and Messaging must own their original moderation lock SQL: got %v", actual)
	}
}
