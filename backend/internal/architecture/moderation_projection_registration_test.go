package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"strconv"
	"strings"
	"testing"
)

const (
	notificationsPostgresAdapter = "internal/modules/notifications/infrastructure/postgres"
	notificationsPostgresWiring  = "internal/modules/notifications/wiring/postgres"
	moderationDeliverySQL        = notificationsPostgresAdapter + "/outbox.go"
	moderationPostgresAdapter    = "internal/modules/moderation/infrastructure/postgres"
	moderationPostgresWiring     = "internal/modules/moderation/wiring/postgres"
	moderationOwner              = moderationPostgresAdapter + "/projection.go"
	moderationMarkerBinding      = moderationPostgresWiring + "/projection.go"
	moderationMarkerSeal         = "internal/platform/moderationprojection/delivered_update.go"
	moderationWorkerRoot         = notificationsPostgresWiring + "/workers.go"
)

// This pins one jointly composed projection and its worker route, not every
// write to either table, foreign keys or other database-native effects.
var moderationProjectionPins = []caseBatchFunction{
	{moderationDeliverySQL, "(s Queue) Moderation", "151f9bcadc1671008d84af1c9f511b600ff9fcb1d3595ae6bb8ab5c545a1d717"},
	{moderationDeliverySQL, "moderationStatement", "56a50c91d7ee1b490ab34ed2d59fe56051f79883224a76c2f69098385b9165b2"},
	{moderationDeliverySQL, "NewProjectionQueue", "fdb234e8bfc60f24ebeddc54b349cd386537aa2ae36fada0ea9b0b263d490d1a"},
	{moderationOwner, "DeliveredMarkerContribution", "df35e148c8382684b3733f5d80a7c36057cda274e340c042e814b2ee23c715e3"},
	{moderationMarkerBinding, "ProjectionDeliveredMarker", "1e0d2ea34be22000d4c2d56c491802ded2ab857b525d25d2b905aeb293d2cd8d"},
	{moderationMarkerSeal, "NewDeliveredUpdate", "ba84ac613294ae20b5dfb86b42f16e86ab2c1a687316c99b03d5f0ee093465b8"},
	{moderationMarkerSeal, "(u DeliveredUpdate) DeliveredUpdateSQL", "d0780503ad867432812a87e3473bcec168b86cc1e01032f1e892c9516a74d428"},
	{"internal/modules/notifications/application/job/outbox.go", "(s Outbox) Moderation", "931a996e2256bfd11a5c099cbbe85193fc988f860554d2ee105ad7056259b69d"},
	{"internal/modules/notifications/transport/worker/run.go", "Run", "6f829b310a9e1113ddee8def6964cf8a1272d7bdb84b172dc88b284b317d914a"},
	{moderationWorkerRoot, "Outbox", "213bb78472283e5307a189a492632cce72466e8783a476d8d4667abac7d6c7c3"},
	{moderationWorkerRoot, "RunWorker", "7f82fd6f19e3a2f90074456186d5936269d9b7eb5e0f7e6203546f33c345ab49"},
	{"internal/app/worker.go", "configureDelivery", "e5c060a16a21a21a8e61425955b5b6c03e58c575656782ff2f79969c588a92cb"},
}

func moderationPrefixMatches(source string) bool {
	file, err := parser.ParseFile(token.NewFileSet(), "projection.go", source, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	count := 0
	for _, decl := range file.Decls {
		cons, ok := decl.(*ast.GenDecl)
		if !ok || cons.Tok != token.CONST {
			continue
		}
		for _, spec := range cons.Specs {
			values, ok := spec.(*ast.ValueSpec)
			if !ok || len(values.Names) != 1 || values.Names[0].Name != "moderationProjectionPrefix" || len(values.Values) != 1 {
				continue
			}
			literal, ok := values.Values[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return false
			}
			sql, err := strconv.Unquote(literal.Value)
			if err != nil || signalDigest(sql) != "6897fffb93a34684983a86a3c1fe2876035b498fcfec0e7ebd259704f1bc9958" {
				return false
			}
			count++
		}
	}
	return count == 1
}

func moderationProjectionSites(path string, source []byte) (map[string]int, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, source, parser.SkipObjectResolution)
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
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id != name {
				switch id.Name {
				case "ProjectionDeliveredMarker", "DeliveredMarkerContribution", "NewDeliveredUpdate", "DeliveredUpdateSQL",
					"NewProjectionQueue", "moderationStatement", "moderationProjectionPrefix":
					out[path+":"+scope+":"+id.Name]++
				}
			}
			return true
		})
	}
	return out, nil
}

var moderationProjectionExpectedSites = map[string]int{
	moderationOwner + ":DeliveredMarkerContribution:NewDeliveredUpdate":                1,
	moderationMarkerBinding + ":ProjectionDeliveredMarker:DeliveredMarkerContribution": 1,
	moderationDeliverySQL + ":<package>:moderationProjectionPrefix":                    1,
	moderationDeliverySQL + ":moderationStatement:DeliveredUpdateSQL":                  1,
	moderationDeliverySQL + ":moderationStatement:moderationProjectionPrefix":          1,
	moderationDeliverySQL + ":Moderation:moderationStatement":                          1,
	moderationWorkerRoot + ":Outbox:NewProjectionQueue":                                1,
	"internal/app/worker.go:configureDelivery:ProjectionDeliveredMarker":               1,
}

func TestModerationProjectionRegistration(t *testing.T) {
	files := os.DirFS("../..")
	for _, pin := range moderationProjectionPins {
		if !caseBatchFunctionMatches(readSignalGuardFile(t, files, pin.path), pin) {
			t.Errorf("registered moderation projection changed: %s %s", pin.path, pin.signature)
		}
	}
	if !moderationPrefixMatches(readSignalGuardFile(t, files, moderationDeliverySQL)) {
		t.Error("registered Delivery selection and inbox prefix changed")
	}
	actual := map[string]int{}
	for _, root := range []string{"internal", "cmd"} {
		err := fs.WalkDir(files, root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			source, err := fs.ReadFile(files, path)
			if err != nil {
				return err
			}
			found, err := moderationProjectionSites(path, source)
			maps.Copy(actual, found)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !maps.Equal(actual, moderationProjectionExpectedSites) {
		t.Errorf("unexpected Moderation projection contribution or use: %v", actual)
	}
}

func TestModerationProjectionRegistrationRejectsChanges(t *testing.T) {
	files := os.DirFS("../..")
	source := readSignalGuardFile(t, files, moderationDeliverySQL)
	for _, tc := range []struct{ name, before, after string }{
		{"no pending order", "ORDER BY n.created_at, n.id LIMIT", "LIMIT"},
		{"locks recipient too", "FOR UPDATE OF n SKIP LOCKED", "FOR UPDATE SKIP LOCKED"},
		{"wait instead of skip", "SKIP LOCKED", ""},
		{"inactive allowed", " AND a.status='active'", ""},
		{"overwrites inbox", "DO NOTHING", "DO UPDATE SET created_at=excluded.created_at"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			modified := strings.Replace(source, tc.before, tc.after, 1)
			if modified == source || moderationPrefixMatches(modified+"\n/*\n"+source+"\n*/") {
				t.Fatal("registered Delivery prefix accepted a changed actual declaration")
			}
		})
	}
	for _, tc := range []struct{ signature, before, after string }{
		{"(s Queue) Moderation", "s.pool.Exec(ctx, statement, limit)", "anotherExecutor.Exec(ctx, statement, limit)"},
		{"moderationStatement", "moderationProjectionPrefix + update", "update"},
		{"DeliveredMarkerContribution", "FROM pending WHERE n.id=pending.id", "FROM pending WHERE n.recipient_id=pending.recipient_id"},
		{"(s Outbox) Moderation", "s.Queue.Moderation(ctx, BatchSize)", "s.Queue.Moderation(ctx, 1)"},
		{"configureDelivery", "moderation.ProjectionDeliveredMarker()", "someOtherMarker()"},
	} {
		t.Run(tc.signature, func(t *testing.T) {
			for _, pin := range moderationProjectionPins {
				if pin.signature != tc.signature {
					continue
				}
				originalSource := readSignalGuardFile(t, files, pin.path)
				original := caseBatchDeclaration(originalSource, pin.signature)
				modified := strings.Replace(original, tc.before, tc.after, 1)
				if modified == original || caseBatchFunctionMatches(strings.Replace(originalSource, original, modified, 1)+"\n/*\n"+original+"\n*/", pin) {
					t.Fatal("registered joint projection accepted the changed declaration")
				}
				return
			}
			t.Fatal("missing registered production declaration")
		})
	}
	unexpected := "internal/wrong.go:<package>:ProjectionDeliveredMarker"
	actual, err := moderationProjectionSites("internal/wrong.go", []byte("package wrong; var borrowed=moderation.ProjectionDeliveredMarker"))
	if err != nil || actual[unexpected] != 1 || moderationProjectionExpectedSites[unexpected] != 0 {
		t.Fatal("unexpected owner reference was not detected")
	}
}

func TestModerationProjectionSealRestrictedImports(t *testing.T) {
	for _, tc := range []struct {
		dir     string
		allowed bool
	}{
		{moderationPostgresAdapter, true},
		{moderationPostgresWiring, true},
		{notificationsPostgresWiring, true},
		{notificationsPostgresAdapter, true},
		{"internal/modules/notifications", false},
		{notificationsPostgresAdapter + "/staff", false},
		{"internal/modules/notifications/transport/worker", false},
		{"internal/modules/notifications/contract", false},
		{"internal/modules/notifications/application/job", false},
		{"internal/modules/moderation", false},
		{"internal/modules/moderation/domain", false},
		{"internal/modules/moderation/application", false},
		{"internal/modules/moderation/transport/http", false},
		{moderationPostgresAdapter + "/staff", false},
		{"internal/modules/deletion", false},
		{"internal/app", false},
	} {
		source := "package fixture; import seal \"" + root + "platform/moderationprojection\""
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
