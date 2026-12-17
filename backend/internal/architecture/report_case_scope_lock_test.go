package architecture

import (
	"go/ast"
	"go/token"
	"maps"
	"os"
	"strconv"
	"testing"
)

const reportCaseRegionDigest = "9cebc0150dbabb5aa159977e3388ac37671207dc32c0bd2ae77dd7f70687cd94"

func TestReportCaseScopeLockBelongsToRescue(t *testing.T) {
	actual := map[string]int{}
	productionFiles(t, "internal", func(path string, file *ast.File) {
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if ok && literal.Kind == token.STRING {
				statement, err := strconv.Unquote(literal.Value)
				if err == nil && signalDigest(statement) == reportCaseRegionDigest {
					actual[path]++
				}
			}
			return true
		})
	})
	want := map[string]int{casePostgresAdapter + "/staff/case_actions.go": 1}
	if !maps.Equal(actual, want) {
		t.Fatalf("report case region locking belongs to Rescue and must retain the original SQL: got %v", actual)
	}
}

func TestReportCaseScopeLockUsesTheExistingCaseBinding(t *testing.T) {
	files := os.DirFS("../..")
	for _, pin := range []caseBatchFunction{
		{"internal/modules/cases/infrastructure/postgres/staff/case_actions.go", "(s Store) LockReportCaseRegion", "2f44bae5ea95f631d991fde7d067a132d0528cd14e31b33ac8e7fdb110077dd8"},
		{"internal/modules/staff/infrastructure/postgres/store.go", "(s Store) LockReportCaseRegion", "daa67b05b9570e0e3a1d8e9424533bbe91517a70fe934c377c290e2dabb708e0"},
		{"internal/modules/staff/infrastructure/postgres/store.go", "(s Store) Cases", "4b21f0bd3304bb776812d5a9c689edb4a85685884fcc7b4f967331be4f5d3115"},
	} {
		if !caseBatchFunctionMatches(readSignalGuardFile(t, files, pin.path), pin) {
			t.Errorf("registered report case scope lock changed: %s %s", pin.path, pin.signature)
		}
	}
}
