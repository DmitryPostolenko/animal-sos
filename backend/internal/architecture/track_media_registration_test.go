package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"strings"
	"testing"
)

// This pins the named jointly composed operation, not all media writes.
const (
	trackMediaSQLFile = "internal/modules/deletion/infrastructure/postgres/request_sql.go"
	trackMediaBind    = "internal/modules/deletion/infrastructure/postgres/intake.go"
	trackMediaUnit    = "internal/modules/deletion/infrastructure/postgres/unit.go"
	trackMediaModule  = "internal/modules/deletion/wiring/postgres/module.go"
	trackMediaApp     = "internal/modules/deletion/application/intake.go"
	trackMediaOwner   = mediaPostgresAdapter + "/erasure_tracking.go"
	trackMediaRoot    = mediaPostgresWiring + "/erasure_tracking.go"
	trackMediaSeal    = "internal/platform/erasuretracking/cleanup_update.go"
)

var trackMediaRegistration = []caseBatchFunction{
	{trackMediaSQLFile, "trackObjects", "380f1dafd7b8ce9883be1968d0abef3716512a738b3462b94e6ee7191f464ce0"},
	{trackMediaBind, "(s Store) TrackMedia", "d456955a7598b66e9a775cde8ae6015dda4cb80406c6a9b41fe14054333e4c70"},
	{trackMediaBind, "Bind", "e324fc0afd363e0b46ef392a538b9e2894a3df53384a00129af8c04322b807fd"},
	{trackMediaUnit, "(u Unit) Store", "9dcf2d06e85db3d54ea2f9e643b4ae8cfd3b43f376e275230e9c956fcbe94c2b"},
	{trackMediaUnit, "(u Unit) Recover", "29eb9b1077a0bebd689a97b3a9f42c442e0a5a671709e7dd5db76d1597874550"},
	{trackMediaModule, "New", "b5fc8816240f5f44f610ad2dfb193f2dae631c70b88b12d104f864ef8d2575f1"},
	{trackMediaApp, "(s Intake) startAccount", "2b42bde52087d863d0032f6d9398e711c2a959742101182de5f2fc5e70d056bf"},
	{trackMediaApp, "(s Intake) startCase", "104c2d3fe8a3c339560eb4b716f991ee1076a79cbf7ce6a917adf408a379b675"},
	{trackMediaOwner, "ErasureCleanupContribution", "8262e4a92e0db5ae0de8f8440cd7d96d9cb0065bf39d33d5b4941b02d26d5fbb"},
	{trackMediaRoot, "ErasureCleanupTracking", "66edf24f277d22bbaba485bc480636842f3196035b0253ca0c4197a50e25b0f7"},
	{trackMediaSeal, "NewCleanupUpdate", "927d482d31e6286b867cca945f646dbb9bb3332e4ac99c293e0ca1f2510f9a90"},
	{trackMediaSeal, "(u CleanupUpdate) CleanupUpdateSQL", "16e7230044542571e291df8bf9d7a2e799732c164e07d28046690b708894bb38"},
}

type trackMediaWire struct{ file, function string }

var trackMediaWires = []trackMediaWire{
	{"internal/app/api.go", "configureAPI"},
	{"internal/app/worker.go", "configureWorker"},
	{"internal/app/deletion.go", "runJournalRecovery"},
}

func hasTrackMediaWire(source, function string) bool {
	files := token.NewFileSet()
	decl := "package binding\n" + caseBatchDeclaration(source, function)
	file, err := parser.ParseFile(files, "wiring.go", decl, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	calls, correct := 0, 0
	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		from, to := files.Position(fn.Fun.Pos()).Offset, files.Position(fn.Fun.End()).Offset
		if decl[from:to] != "deletion.New" {
			return true
		}
		calls++
		if len(fn.Args) >= 4 {
			arg := fn.Args[len(fn.Args)-4]
			from, to = files.Position(arg.Pos()).Offset, files.Position(arg.End()).Offset
			if decl[from:to] == "media.ErasureCleanupTracking()" {
				correct++
			}
		}
		return true
	})
	return correct == 1 && calls == 1
}

func trackMediaRefs(file string, source []byte) (map[string]int, error) {
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	refs := map[string]int{}
	for _, decl := range parsed.Decls {
		scope := "<package>"
		var name *ast.Ident
		if fn, ok := decl.(*ast.FuncDecl); ok {
			scope, name = fn.Name.Name, fn.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id != name {
				switch id.Name {
				case "ErasureCleanupTracking", "ErasureCleanupContribution", "NewCleanupUpdate", "CleanupUpdateSQL", "trackObjects", "trackObjectLinks":
					refs[file+":"+scope+":"+id.Name]++
				}
			}
			return true
		})
	}
	return refs, nil
}

func TestTrackMediaMixedStatementRegistration(t *testing.T) {
	files := os.DirFS("../..")
	for _, pin := range trackMediaRegistration {
		source := readSignalGuardFile(t, files, pin.path)
		if !caseBatchFunctionMatches(source, pin) {
			t.Errorf("registered TrackMedia composition changed: %s %s", pin.path, pin.signature)
		}
	}
	want := map[string]int{
		trackMediaRoot + ":ErasureCleanupTracking:ErasureCleanupContribution": 1,
		trackMediaOwner + ":ErasureCleanupContribution:NewCleanupUpdate":      1,
		trackMediaBind + ":TrackMedia:trackObjects":                           1,
		trackMediaSQLFile + ":trackObjects:CleanupUpdateSQL":                  1,
	}
	want[trackMediaSQLFile+":<package>:trackObjectLinks"] = 1
	want[trackMediaSQLFile+":trackObjects:trackObjectLinks"] = 1
	for _, wire := range trackMediaWires {
		if !hasTrackMediaWire(readSignalGuardFile(t, files, wire.file), wire.function) {
			t.Errorf("missing genuine Media tracking leg in %s", wire.file)
		}
		want[wire.file+":"+wire.function+":ErasureCleanupTracking"] = 1
	}
	actual := map[string]int{}
	for _, base := range []string{"internal", "cmd"} {
		err := fs.WalkDir(files, base, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := fs.ReadFile(files, path)
			if err != nil {
				return err
			}
			found, err := trackMediaRefs(path, src)
			maps.Copy(actual, found)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !maps.Equal(actual, want) {
		t.Errorf("unexpected TrackMedia producer or use: %v", actual)
	}
}

func TestTrackMediaRegistrationRejectsChanges(t *testing.T) {
	files := os.DirFS("../..")
	for _, tc := range []struct{ signature, before, after string }{
		{"trackObjects", "trackObjectLinks+update", "update"},
		{"trackObjects", "return tx.Exec", "return anotherTransaction.Exec"},
		{"trackObjects", "if err != nil", "if _ = err; false"},
		{"ErasureCleanupContribution", "FROM tracked WHERE", "FROM public.deletion_job_objects tracked WHERE"},
		{"ErasureCleanupContribution", "least(o.delete_after,clock_timestamp())", "least(o.delete_after,statement_timestamp())"},
		{"(s Store) TrackMedia", "pgtype.UUID(account), pgtype.UUID(incident)", "pgtype.UUID(incident), pgtype.UUID(account)"},
	} {
		t.Run(tc.before, func(t *testing.T) {
			for _, pin := range trackMediaRegistration {
				if pin.signature != tc.signature {
					continue
				}
				source := readSignalGuardFile(t, files, pin.path)
				original := caseBatchDeclaration(source, pin.signature)
				modified := strings.Replace(original, tc.before, tc.after, 1)
				if modified == original || caseBatchFunctionMatches(strings.Replace(source, original, modified, 1)+"\n/*\n"+original+"\n*/", pin) {
					t.Fatal("registered ownership invariant accepted a changed declaration")
				}
				return
			}
			t.Fatal("missing pinned declaration")
		})
	}
	source := "package fixture\nfunc compose() { deletion.New(nil, /* media.ErasureCleanupTracking() */ wrong(), a, b, c) }"
	if hasTrackMediaWire(source, "compose") {
		t.Fatal("a comment satisfied the actual producer check")
	}
	refs, err := trackMediaRefs("internal/wrong.go", []byte("package fixture; var borrowed = media.ErasureCleanupTracking"))
	if err != nil || refs["internal/wrong.go:<package>:ErasureCleanupTracking"] != 1 {
		t.Fatalf("wrong scope was not visible to the reference census: %v %v", refs, err)
	}
}

func TestTrackMediaSealRestrictedImports(t *testing.T) {
	for _, tc := range []struct {
		dir     string
		allowed bool
	}{
		{mediaPostgresWiring, true},
		{mediaPostgresAdapter, true},
		{"internal/modules/media", false},
		{"internal/modules/media/application", false},
		{"internal/modules/media/domain", false},
		{"internal/modules/media/infrastructure/object", false},
		{mediaPostgresAdapter + "/staff", false},
		{deletionPostgresWiring, true},
		{deletionPostgresAdapter, true},
		{"internal/modules/media/contract", false},
		{"internal/modules/deletion", false},
		{"internal/modules/deletion/application", false},
		{"internal/modules/deletion/domain", false},
		{"internal/modules/deletion/infrastructure/journal", false},
		{deletionPostgresAdapter + "/staff", false},
		{"internal/modules/cases", false},
		{"internal/app", false},
	} {
		source := "package fixture; import seal \"" + root + "platform/erasuretracking\""
		file, err := parser.ParseFile(token.NewFileSet(), "fixture.go", source, 0)
		if err != nil {
			t.Fatal(err)
		}
		issue := packageViolation(tc.dir, file)
		if (tc.allowed && issue != "") || (!tc.allowed && !strings.Contains(issue, "restricted to trusted infrastructure composition")) {
			t.Errorf("%s: allowed=%t, violation=%q", tc.dir, tc.allowed, issue)
		}
	}
}
