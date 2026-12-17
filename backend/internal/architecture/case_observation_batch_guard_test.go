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
	observationOwner  = "internal/modules/cases/infrastructure/postgres/erasure_observation.go"
	observationRoot   = "internal/modules/cases/wiring/postgres/erasure_observation.go"
	observationBatch  = "internal/modules/deletion/infrastructure/postgres/cleanup_sql.go"
	observationQueue  = "internal/modules/deletion/infrastructure/postgres/cleanup.go"
	observationToken  = "internal/platform/erasurebatch/case_observation.go"
	outboxOwner       = "internal/modules/cases/infrastructure/postgres/erasure_outbox.go"
	outboxRoot        = "internal/modules/cases/wiring/postgres/erasure_outbox.go"
	outboxToken       = "internal/platform/erasurebatch/case_outbox.go"
	senderOutboxOwner = "internal/modules/cases/infrastructure/postgres/erasure_sender_outbox.go"
	senderOutboxRoot  = "internal/modules/cases/wiring/postgres/erasure_sender_outbox.go"
	senderOutboxToken = "internal/platform/erasurebatch/sender_outbox.go"
	observationWire   = "internal/modules/deletion/wiring/postgres/module.go"
)

type caseBatchFunction struct{ path, signature, hash string }

var caseBatchFunctions = []caseBatchFunction{
	{observationOwner, "CaseObservationContribution", "2b78b6070363e3926a85880cd0eef69d078dc8806aa3bd49a1a207c609a68cdf"},
	{observationRoot, "ErasureObservationDelete", "fe04781d1d9b70b81ec2b3229646c4b2938bdb10d51e3e5f475e47e0be7f468c"},
	{observationBatch, "runErasure", "8330e48c196690d5e4ad7b422c7e4eb90162bca60b182a088448455daab2abc0"},
	{observationBatch, "eraseCase", "65a984e5cf780bfb4576f4a5eb55c6acff1084d4674686bf7bec03e91bdc98ef"},
	{observationQueue, "(s Queue) Attempt", "f0a8c739fe1e85aed07b8e974bb303ec95a6085be2c0ea9770eaff3031f8e4ca"},
	{observationQueue, "(r cleanupStore) EraseCase", "c3882370278a9c9528d8682d5f309ffb4387c6cf456f5e1270edd0eb4a3403a1"},
	{observationQueue, "(s Queue) PruneCase", "bf5cbdfa1d13c66f67c111a96b5e7dfe0f2b31f43b97b84febd588c7786e9d35"},
	{observationToken, "NewCaseObservationDeletion", "da86472e580f4878cbbad9c00c9401521682694b5a2d0ae24a0f3b3eecd5713e"},
	{observationToken, "(d CaseObservationDeletion) CaseObservationSQL", "7725c5536dcb07de549d1318180c765dca52675333c48a012db4d1e8fedc6c0b"},
	{observationWire, "New", "b5fc8816240f5f44f610ad2dfb193f2dae631c70b88b12d104f864ef8d2575f1"},
	{outboxOwner, "CaseOutboxContribution", "1db59ac80618481363baa2c73b0cd7ee0830545139733d1fd4f9f9a551fb6907"},
	{outboxRoot, "ErasureOutboxDelete", "3b316349787c514e78c36e8edf20633179bc48a06645b8989dece8c6ec012fd4"},
	{outboxToken, "NewCaseOutboxDeletion", "e8f25b5bcdd9026cdc0eaec1502a94c6538ef61b53bf864cf145fc647a4ab754"},
	{outboxToken, "(d CaseOutboxDeletion) CaseOutboxSQL", "b0747b07f8eed4393dc77d61df9bd918a0e1845aa9fe0f621507446b8f090f4f"},
	{observationBatch, "eraseAccount", "356e7d9d9a360c6a960b4edf4474dc14a627f0be656d9cc8384faa0576efde42"},
	{observationQueue, "(r cleanupStore) EraseAccount", "222d53d3d76a7defa766bc4378058954bf0b09ba6e19fd02e7dc09bf03a50aea"},
	{senderOutboxOwner, "SenderOutboxContribution", "68af8b747e1bc71703c65ec0b3415dbf5c156ffd4ac1602fcde88a1ea29096bb"},
	{senderOutboxRoot, "ErasureSenderOutboxDelete", "51d7e1fcd462a6fdc0a605b172365db3bc99e119f576235b1f7caada2e788a74"},
	{senderOutboxToken, "NewSenderOutboxDeletion", "f95145d8e479ab4fef03beaf9f85d715d88bd4699e7c63d26c5452fa2988a819"},
	{senderOutboxToken, "(d SenderOutboxDeletion) SenderOutboxSQL", "0e5952e6c66d4f9f01420c3b548c9f40f9030278209bfe7ebc60d64a6e2a4e75"},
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
		if !ok || len(call.Args) < 3 {
			return true
		}
		from, to := files.Position(call.Fun.Pos()).Offset, files.Position(call.Fun.End()).Offset
		if wrapped[from:to] != "deletion.New" {
			return true
		}
		total++
		args := call.Args[len(call.Args)-3:]
		want := []string{"cases.ErasureObservationDelete()", "cases.ErasureOutboxDelete()", "cases.ErasureSenderOutboxDelete()"}
		for i, arg := range args {
			from, to = files.Position(arg.Pos()).Offset, files.Position(arg.End()).Offset
			if wrapped[from:to] != want[i] {
				return true
			}
		}
		correct++
		return true
	})
	return total == 1 && correct == 1
}

var caseBatchReferences = map[string]int{
	senderOutboxOwner + ":SenderOutboxContribution:NewSenderOutboxDeletion":      1,
	senderOutboxRoot + ":ErasureSenderOutboxDelete:SenderOutboxContribution":     1,
	observationBatch + ":eraseAccount:SenderOutboxSQL":                           1,
	observationQueue + ":EraseAccount:eraseAccount":                              1,
	"internal/app/api.go:configureAPI:ErasureSenderOutboxDelete":                 1,
	"internal/app/worker.go:configureWorker:ErasureSenderOutboxDelete":           1,
	"internal/app/deletion.go:runJournalRecovery:ErasureSenderOutboxDelete":      1,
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
				case "NewCaseObservationDeletion", "CaseObservationContribution", "CaseObservationSQL", "ErasureObservationDelete", "NewCaseOutboxDeletion", "CaseOutboxContribution", "CaseOutboxSQL", "ErasureOutboxDelete", "NewSenderOutboxDeletion", "SenderOutboxContribution", "SenderOutboxSQL", "ErasureSenderOutboxDelete", "eraseCase", "eraseAccount":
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
		{"missing sender job statement", "eraseAccount", "\t\tsenderOutboxSQL,\n", ""},
		{"duplicate sender job statement", "eraseAccount", "senderOutboxSQL,", "senderOutboxSQL, senderOutboxSQL,"},
		{"extra account statement", "eraseAccount", "senderOutboxSQL,", "senderOutboxSQL, `SELECT 1`,"},
		{"sender job moved ahead of inbox", "eraseAccount", "`DELETE FROM public.in_app_notifications WHERE recipient_id=$1 OR event_id IN\n\t\t\t(SELECT event_id FROM public.case_messages WHERE sender_id=$1)`,\n\t\tsenderOutboxSQL,", "senderOutboxSQL,\n\t\t`DELETE FROM public.in_app_notifications WHERE recipient_id=$1 OR event_id IN\n\t\t\t(SELECT event_id FROM public.case_messages WHERE sender_id=$1)`,"},
		{"wrong sender outbox adapter", "SenderOutboxContribution", "erasurebatch.NewSenderOutboxDeletion(", "another.NewSenderOutboxDeletion("},
		{"skipped sender seal", "eraseAccount", "senderOutboxSQL, err := outbox.SenderOutboxSQL()\n\tif err != nil", "senderOutboxSQL, err := outbox.SenderOutboxSQL()\n\tif _ = err; false"},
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
	for _, factory := range []string{"ErasureObservationDelete", "ErasureOutboxDelete", "ErasureSenderOutboxDelete"} {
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
	source := "package fixture\nfunc compose() { deletion.New(nil, cases.ErasureObservationDelete(), cases.ErasureOutboxDelete(), /* cases.ErasureSenderOutboxDelete() */ wrong()) }"
	if caseBatchWired(source, "compose") {
		t.Fatal("a comment satisfied the wiring check")
	}
}

func TestCaseObservationBatchRestrictedImports(t *testing.T) {
	for _, tc := range []struct {
		dir     string
		allowed bool
	}{
		{casePostgresWiring, true},
		{casePostgresAdapter, true},
		{"internal/modules/cases", false},
		{"internal/modules/cases/infrastructure/cryptoimpl", false},
		{deletionPostgresWiring, true},
		{deletionPostgresAdapter, true},
		{"internal/modules/cases/contract", false},
		{"internal/modules/cases/application", false},
		{"internal/modules/deletion", false},
		{"internal/modules/deletion/domain", false},
		{"internal/modules/deletion/transport/http", false},
		{deletionPostgresAdapter + "/staff", false},
		{"internal/modules/notifications/infrastructure/postgres", false},
		{"internal/app", false},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "fixture.go", "package fixture; import seal \""+root+"platform/erasurebatch\"", 0)
		if err != nil {
			t.Fatal(err)
		}
		issue := packageViolation(tc.dir, file)
		if (tc.allowed && issue != "") || (!tc.allowed && !strings.Contains(issue, "restricted to trusted infrastructure composition")) {
			t.Errorf("%s: allowed=%t, violation=%q", tc.dir, tc.allowed, issue)
		}
	}
}
