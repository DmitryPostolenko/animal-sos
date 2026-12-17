package architecture

import (
	"go/ast"
	"go/token"
	"maps"
	"os"
	"strconv"
	"testing"
)

const retryCaseLockDigest = "923c0171c29138f4dd4580eba284a3c114b486735d3a033b920b8713e3950f6b"

func TestStaffRetryParentLockBelongsToRescue(t *testing.T) {
	sites := map[string]int{}
	productionFiles(t, "internal", func(path string, file *ast.File) {
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if ok && literal.Kind == token.STRING {
				statement, err := strconv.Unquote(literal.Value)
				if err == nil && signalDigest(statement) == retryCaseLockDigest {
					sites[path]++
				}
			}
			return true
		})
	})
	want := map[string]int{casePostgresAdapter + "/staff/retry_case.go": 1}
	if !maps.Equal(sites, want) {
		t.Fatalf("the original Staff retry parent lock must belong to Rescue: got %v", sites)
	}
}

func TestStaffRetryParentLockUsesTheExistingCaseBinding(t *testing.T) {
	files := os.DirFS("../..")
	for _, pin := range []caseBatchFunction{
		{"internal/modules/cases/infrastructure/postgres/staff/retry_case.go", "(s Store) LockJobCase", "94d91d4a5a27ff698efa5ea3e98c6d8fd5b6f0012c684172556b9903b9e2bcbd"},
		{"internal/modules/staff/infrastructure/postgres/retry_case.go", "(s Store) LockJobCase", "032a76110da4e27e9184fd6ca10834fd50215987bca73ef773419311e40c16a6"},
		{"internal/modules/staff/infrastructure/postgres/store.go", "(s Store) Cases", "4b21f0bd3304bb776812d5a9c689edb4a85685884fcc7b4f967331be4f5d3115"},
	} {
		if !caseBatchFunctionMatches(readSignalGuardFile(t, files, pin.path), pin) {
			t.Errorf("registered Staff retry parent lock changed: %s %s", pin.path, pin.signature)
		}
	}
}
