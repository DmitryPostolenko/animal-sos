package architecture

import (
	"go/ast"
	"go/token"
	"maps"
	"os"
	"strconv"
	"testing"
)

const suspensionLockDigest = "3e1bca2547eb5b84bfd7e46fbc319e8e444043fa78b7c2deea87924dd182d3a8"

func TestCaseSuspensionSelectBelongsToRescue(t *testing.T) {
	found := map[string]int{}
	productionFiles(t, "internal", func(path string, file *ast.File) {
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if ok && literal.Kind == token.STRING {
				statement, err := strconv.Unquote(literal.Value)
				if err == nil && signalDigest(statement) == suspensionLockDigest {
					found[path]++
				}
			}
			return true
		})
	})
	// The ordered row lock must use the original statement, in Rescue only.
	want := map[string]int{casePostgresAdapter + "/staff/moderation_case.go": 1}
	if !maps.Equal(found, want) {
		t.Fatalf("suspension case locking belongs to Rescue and must retain the original SQL: got %v", found)
	}
	const path = casePostgresAdapter + "/staff/moderation_case.go"
	pin := caseBatchFunction{path, "(s Store) LockSuspensionCases", "57178e47d4adbddf2c0b2d9bd32b5436ac769f89801e17ff066ee8604acd4227"}
	if !caseBatchFunctionMatches(readSignalGuardFile(t, os.DirFS("../.."), path), pin) {
		t.Fatal("the suspension selector must use its own transaction, bind the target and scan the original summary in order")
	}
}

func TestRescueSuspensionBindsBothOperationsToTheCallerTransaction(t *testing.T) {
	const path = casePostgresWiring + "/staff_access.go"
	pin := caseBatchFunction{path, "StaffSuspension", "cf74254609a01c279ab1c985579a4dcb7129c5688d09396c60b25a0cae2fe4dd"}
	if !caseBatchFunctionMatches(readSignalGuardFile(t, os.DirFS("../.."), path), pin) {
		t.Fatal("the Rescue suspension store and grant revoker must be bound to the same caller transaction")
	}
}
