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
	outboxOwner      = "internal/modules/cases/internal/infrastructure/postgres/erasure_outbox.go"
	outboxRoot       = "internal/modules/cases/erasure_outbox.go"
	outboxToken      = "internal/platform/erasurebatch/case_outbox.go"
	observationWire  = "internal/modules/deletion/module.go"
)

type caseBatchFunction struct{ path, signature, hash string }

var caseBatchFunctions = []caseBatchFunction{
	{observationOwner, "CaseObservationContribution", "2b78b6070363e3926a85880cd0eef69d078dc8806aa3bd49a1a207c609a68cdf"},
	{observationRoot, "ErasureObservationDelete", "fe04781d1d9b70b81ec2b3229646c4b2938bdb10d51e3e5f475e47e0be7f468c"},
	{observationBatch, "runErasure", "8330e48c196690d5e4ad7b422c7e4eb90162bca60b182a088448455daab2abc0"},
	{observationBatch, "eraseCase", "65a984e5cf780bfb4576f4a5eb55c6acff1084d4674686bf7bec03e91bdc98ef"},
	{observationQueue, "(s Queue) Attempt", "658cffbe4aa59ff7f9e72ca6624525b9e66ad1eef1d9a0ccc7e1e394103c5c28"},
	{observationQueue, "(r cleanupStore) EraseCase", "c3882370278a9c9528d8682d5f309ffb4387c6cf456f5e1270edd0eb4a3403a1"},
	{observationQueue, "(s Queue) PruneCase", "bf5cbdfa1d13c66f67c111a96b5e7dfe0f2b31f43b97b84febd588c7786e9d35"},
	{observationToken, "NewCaseObservationDeletion", "da86472e580f4878cbbad9c00c9401521682694b5a2d0ae24a0f3b3eecd5713e"},
	{observationToken, "(d CaseObservationDeletion) CaseObservationSQL", "7725c5536dcb07de549d1318180c765dca52675333c48a012db4d1e8fedc6c0b"},
	{observationWire, "New", "9cc1cbe6744f336994b9ffd4f5c090def4f1a9abb88b8ce6790304e315eb6565"},
	{outboxOwner, "CaseOutboxContribution", "1db59ac80618481363baa2c73b0cd7ee0830545139733d1fd4f9f9a551fb6907"},
	{outboxRoot, "ErasureOutboxDelete", "3b316349787c514e78c36e8edf20633179bc48a06645b8989dece8c6ec012fd4"},
	{outboxToken, "NewCaseOutboxDeletion", "e8f25b5bcdd9026cdc0eaec1502a94c6538ef61b53bf864cf145fc647a4ab754"},
	{outboxToken, "(d CaseOutboxDeletion) CaseOutboxSQL", "b0747b07f8eed4393dc77d61df9bd918a0e1845aa9fe0f621507446b8f090f4f"},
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
		if !ok || len(call.Args) < 2 {
			return true
		}
		from, to := files.Position(call.Fun.Pos()).Offset, files.Position(call.Fun.End()).Offset
		if wrapped[from:to] != "deletion.New" {
			return true
		}
		total++
		penultimate, last := call.Args[len(call.Args)-2], call.Args[len(call.Args)-1]
		from, to = files.Position(penultimate.Pos()).Offset, files.Position(penultimate.End()).Offset
		before, after := files.Position(last.Pos()).Offset, files.Position(last.End()).Offset
		if wrapped[from:to] == "cases.ErasureObservationDelete()" && wrapped[before:after] == "cases.ErasureOutboxDelete()" {
			correct++
		}
		return true
	})
	return total == 1 && correct == 1
}

var caseBatchReferences = map[string]int{
	outboxOwner + ":CaseOutboxContribution:NewCaseOutboxDeletion":                1,
	outboxRoot + ":ErasureOutboxDelete:CaseOutboxContribution":                   1,
	observationBatch + ":eraseCase:CaseOutboxSQL":                                1,
	"internal/app/api.go:configureAPI:ErasureOutboxDelete":                       1,
	"internal/app/worker.go:configureWorker:ErasureOutboxDelete":                 1,
	"internal/app/deletion.go:runJournalRecovery:ErasureOutboxDelete":            1,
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
				case "NewCaseObservationDeletion", "CaseObservationContribution", "CaseObservationSQL", "ErasureObservationDelete", "NewCaseOutboxDeletion", "CaseOutboxContribution", "CaseOutboxSQL", "ErasureOutboxDelete", "eraseCase":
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
			t.Errorf("trusted case erasure batch chain changed: %s %s", pin.path, pin.signature)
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
		t.Errorf("unexpected case batch contributor or consumer sites: %v", got)
	}
}

func TestCaseObservationBatchRejectsChanges(t *testing.T) {
	files := os.DirFS("../..")
	for _, tc := range []struct{ name, signature, before, after string }{
		{"missing second statement", "eraseCase", "\t\toutboxSQL,\n", ""},
		{"duplicate second statement", "eraseCase", "outboxSQL,", "outboxSQL, outboxSQL,"},
		{"extra before second statement", "eraseCase", "outboxSQL,", "`SELECT 1`, outboxSQL,"},
		{"outbox moved after inbox", "eraseCase", "outboxSQL,\n\t\t`DELETE FROM public.in_app_notifications WHERE case_id=$1`,", "`DELETE FROM public.in_app_notifications WHERE case_id=$1`,\n\t\toutboxSQL,"},
		{"wrong outbox adapter", "CaseOutboxContribution", "erasurebatch.NewCaseOutboxDeletion(", "another.NewCaseOutboxDeletion("},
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
	for _, factory := range []string{"ErasureObservationDelete", "ErasureOutboxDelete"} {
		filename := "internal/app/wrong.go"
		refs, err := caseBatchFileReferences(filename, []byte("package app; var borrowed = cases."+factory))
		key := filename + ":<package>:" + factory
		if err != nil || len(refs) != 1 || refs[key] != 1 || caseBatchReferences[key] != 0 {
			t.Fatalf("unexpected alternate producer reference: %v %v", refs, err)
		}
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
	source := "package fixture\nfunc compose() { deletion.New(nil, cases.ErasureObservationDelete(), /* cases.ErasureOutboxDelete() */ wrong()) }"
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
