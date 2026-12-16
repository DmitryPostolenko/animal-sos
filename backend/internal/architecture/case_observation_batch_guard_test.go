package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"strings"
	"testing"
)

// This is an infrastructure-cohort gate, not a general data-flow solver.
const (
	observationOwner = "internal/modules/cases/internal/infrastructure/postgres/erasure_observation.go"
	observationRoot  = "internal/modules/cases/erasure_observation.go"
	observationBatch = "internal/modules/deletion/internal/infrastructure/postgres/cleanup_sql.go"
	observationQueue = "internal/modules/deletion/internal/infrastructure/postgres/cleanup.go"
	observationToken = "internal/platform/erasurebatch/case_observation.go"
	observationWire  = "internal/modules/deletion/module.go"
)

type caseBatchFunction struct{ path, signature, hash string }

var caseBatchFunctions = []caseBatchFunction{
	{observationOwner, "CaseObservationContribution", "2b78b6070363e3926a85880cd0eef69d078dc8806aa3bd49a1a207c609a68cdf"},
	{observationRoot, "ErasureObservationDelete", "fe04781d1d9b70b81ec2b3229646c4b2938bdb10d51e3e5f475e47e0be7f468c"},
	{observationBatch, "runErasure", "8330e48c196690d5e4ad7b422c7e4eb90162bca60b182a088448455daab2abc0"},
	{observationBatch, "eraseCase", "6a45a0c1953c269c0b8931fdc26d8cb96b97cd9f6f47bde3507b544f296d2465"},
	{observationQueue, "(s Queue) Attempt", "edbe52e0abada847c625d8734505563f1950b870c32ce9ac266cdb0f7c25781c"},
	{observationQueue, "(r cleanupStore) EraseCase", "d07123945fbc7cc60d2af0104e9ad17aec9a3f45cddf8daff6b7c2af8d3eab0d"},
	{observationQueue, "(s Queue) PruneCase", "7907f143005fe103543918baf1525318474aefadb0a77ed338af170a7fe993b7"},
	{observationToken, "NewCaseObservationDeletion", "da86472e580f4878cbbad9c00c9401521682694b5a2d0ae24a0f3b3eecd5713e"},
	{observationToken, "(d CaseObservationDeletion) CaseObservationSQL", "7725c5536dcb07de549d1318180c765dca52675333c48a012db4d1e8fedc6c0b"},
	{observationWire, "New", "fa62b3ee0b063757643fd4f0936f2e0f3ef468a8032b1b703039f5a7be4c215f"},
}

// Each direct critical function is pinned along the small ownership chain.
// The preexisting SQL guard independently attributes the original literal
// to Cases; these pins cover data alone, placement and the one batch drain.
func caseBatchFunctionMatches(source string, pin caseBatchFunction) bool {
	decl := caseBatchDeclaration(source, pin.signature)
	return decl != "" && signalDigest(decl) == pin.hash
}

func caseBatchDeclaration(source, signature string) string {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "pinned.go", source, parser.SkipObjectResolution)
	if err != nil {
		return ""
	}
	found := ""
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		from, to := files.Position(fn.Pos()).Offset, files.Position(fn.End()).Offset
		actual := source[from:to]
		if strings.HasPrefix(actual, "func "+signature+"(") {
			if found != "" {
				return ""
			}
			found = actual
		}
	}
	return found
}

func caseBatchWired(source, name string) bool {
	decl := caseBatchDeclaration(source, name)
	if decl == "" {
		return false
	}
	files := token.NewFileSet()
	wrapped := "package pinned\n" + decl
	file, err := parser.ParseFile(files, "wire.go", wrapped, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	correct, total := 0, 0
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		from, to := files.Position(call.Fun.Pos()).Offset, files.Position(call.Fun.End()).Offset
		if wrapped[from:to] != "deletion.New" {
			return true
		}
		total++
		last := call.Args[len(call.Args)-1]
		from, to = files.Position(last.Pos()).Offset, files.Position(last.End()).Offset
		if wrapped[from:to] == "cases.ErasureObservationDelete()" {
			correct++
		}
		return true
	})
	return total == 1 && correct == 1
}

var caseBatchReferences = map[string]int{
	observationOwner + ":CaseObservationContribution:NewCaseObservationDeletion": 1,
	observationRoot + ":ErasureObservationDelete:CaseObservationContribution":    1,
	observationBatch + ":eraseCase:CaseObservationSQL":                           1,
	observationQueue + ":EraseCase:eraseCase":                                    1,
	observationQueue + ":PruneCase:eraseCase":                                    1,
	"internal/app/api.go:configureAPI:ErasureObservationDelete":                  1,
	"internal/app/worker.go:configureWorker:ErasureObservationDelete":            1,
	"internal/app/deletion.go:runJournalRecovery:ErasureObservationDelete":       1,
}

func caseBatchFileReferences(filename string, source []byte) (map[string]int, error) {
	file, err := parser.ParseFile(token.NewFileSet(), filename, source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, decl := range file.Decls {
		scope := "<package>"
		var name *ast.Ident
		if fn, ok := decl.(*ast.FuncDecl); ok {
			scope, name = fn.Name.Name, fn.Name
		}
		ast.Inspect(decl, func(node ast.Node) bool {
			if id, ok := node.(*ast.Ident); ok && id != name {
				switch id.Name {
				case "NewCaseObservationDeletion", "CaseObservationContribution", "CaseObservationSQL", "ErasureObservationDelete", "eraseCase":
					out[filename+":"+scope+":"+id.Name]++
				}
			}
			return true
		})
	}
	return out, nil
}

func TestCaseObservationBatchOwner(t *testing.T) {
	files := os.DirFS("../..")
	for _, pin := range caseBatchFunctions {
		source := readSignalGuardFile(t, files, pin.path)
		if !caseBatchFunctionMatches(source, pin) {
			t.Errorf("trusted case observation chain changed: %s %s", pin.path, pin.signature)
		}
	}
	for _, wire := range []struct{ file, name string }{
		{"internal/app/api.go", "configureAPI"},
		{"internal/app/worker.go", "configureWorker"},
		{"internal/app/deletion.go", "runJournalRecovery"},
	} {
		if !caseBatchWired(readSignalGuardFile(t, files, wire.file), wire.name) {
			t.Errorf("missing sealed Cases constructor argument in %s", wire.file)
		}
	}
	got := map[string]int{}
	for _, root := range []string{"internal", "cmd"} {
		err := fs.WalkDir(files, root, func(filename string, info fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path.Base(filename), ".go") || strings.HasSuffix(filename, "_test.go") {
				return nil
			}
			data, err := fs.ReadFile(files, filename)
			if err != nil {
				return err
			}
			refs, err := caseBatchFileReferences(filename, data)
			for ref, n := range refs {
				got[ref] += n
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !maps.Equal(got, caseBatchReferences) {
		t.Errorf("unexpected case observation contributor or consumer sites: %v", got)
	}
}

func TestCaseObservationBatchRejectsChanges(t *testing.T) {
	files := os.DirFS("../..")
	for _, tc := range []struct{ name, signature, before, after string }{
		{"missing fourth statement", "eraseCase", "\t\tobservationSQL,\n", ""},
		{"moved fourth statement", "eraseCase", "observationSQL,\n\t\t`DELETE FROM public.case_follows WHERE case_id=$1`", "`DELETE FROM public.case_follows WHERE case_id=$1`,\n\t\tobservationSQL"},
		{"duplicate fourth statement", "eraseCase", "observationSQL,", "observationSQL, observationSQL,"},
		{"added statement", "eraseCase", "observationSQL,", "observationSQL, `SELECT 1`,"},
		{"wrong creator", "CaseObservationContribution", "erasurebatch.NewCaseObservationDeletion(", "another.NewCaseObservationDeletion("},
		{"changed UUID binding", "runErasure", "batch.Queue(sql, id)", "batch.Queue(sql, id.String())"},
		{"skipped slot validation", "eraseCase", "if err != nil {", "if false {"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, pin := range caseBatchFunctions {
				if pin.signature != tc.signature {
					continue
				}
				source := readSignalGuardFile(t, files, pin.path)
				mutated := strings.Replace(source, tc.before, tc.after, 1)
				if mutated == source || caseBatchFunctionMatches(mutated, pin) {
					t.Fatal("invalid ownership mutation was not rejected")
				}
				return
			}
			t.Fatal("missing pinned test subject")
		})
	}
	refs, err := caseBatchFileReferences("internal/app/wrong.go", []byte("package app; var borrowed = cases.ErasureObservationDelete"))
	if err != nil || len(refs) != 1 || caseBatchReferences["internal/app/wrong.go:<package>:ErasureObservationDelete"] != 0 {
		t.Fatalf("unexpected alternate producer reference: %v %v", refs, err)
	}
}

func TestCaseObservationBatchRejectsCommentDecoys(t *testing.T) {
	files := os.DirFS("../..")
	for _, pin := range caseBatchFunctions {
		if pin.signature != "eraseCase" {
			continue
		}
		source := readSignalGuardFile(t, files, pin.path)
		original := caseBatchDeclaration(source, pin.signature)
		changed := strings.Replace(original, "observationSQL,", "observationSQL, `SELECT 1`,", 1)
		if changed == original || caseBatchFunctionMatches(strings.Replace(source, original, changed, 1)+"\n/*\n"+original+"\n*/", pin) {
			t.Fatal("a comment hid the modified production body")
		}
	}
	source := "package fixture\nfunc compose() { deletion.New(nil, /* cases.ErasureObservationDelete() */ wrong()) }"
	if caseBatchWired(source, "compose") {
		t.Fatal("a comment satisfied the wiring check")
	}
}

func TestCaseObservationBatchRestrictedImports(t *testing.T) {
	for _, dir := range []string{
		"internal/modules/cases/contract",
		"internal/modules/cases/internal/application",
		"internal/modules/deletion/internal/domain",
		"internal/modules/deletion/internal/transport/http",
		"internal/modules/notifications/internal/infrastructure/postgres",
		"internal/app",
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "fixture.go", "package fixture; import \""+root+"platform/erasurebatch\"", 0)
		if err != nil {
			t.Fatal(err)
		}
		if issue := packageViolation(dir, file); !strings.Contains(issue, "restricted to trusted infrastructure composition") {
			t.Errorf("%s can import the infrastructure contribution: %q", dir, issue)
		}
	}
}
