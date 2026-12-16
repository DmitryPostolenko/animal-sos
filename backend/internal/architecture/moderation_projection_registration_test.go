package architecture

import (
	"os"
	"strings"
	"testing"
)

// This registration pins one mixed projection and its worker route, not
// every write to either table, its foreign keys or other database effects.
var moderationProjectionPins = []caseBatchFunction{
	{"internal/modules/notifications/internal/infrastructure/postgres/outbox.go", "(s Queue) Moderation", "b71c29e72bd7139e515d8bfe529bb49e8425659e89e115665516bbf5e234a2ca"},
	{"internal/modules/notifications/internal/application/job/outbox.go", "(s Outbox) Moderation", "931a996e2256bfd11a5c099cbbe85193fc988f860554d2ee105ad7056259b69d"},
	{"internal/modules/notifications/internal/transport/worker/run.go", "Run", "6f829b310a9e1113ddee8def6964cf8a1272d7bdb84b172dc88b284b317d914a"},
	{"internal/modules/notifications/workers.go", "Outbox", "f2a508a66165daaadddd90d178d0594024a52a7eeb07fd0584e3802c70033b44"},
	{"internal/modules/notifications/workers.go", "RunWorker", "02e0e74b42a6fee489f185ee3495c408ac4adc7f437f734512e3bba32cd0fff9"},
}

func TestModerationProjectionRegistration(t *testing.T) {
	files := os.DirFS("../..")
	for _, pin := range moderationProjectionPins {
		if !caseBatchFunctionMatches(readSignalGuardFile(t, files, pin.path), pin) {
			t.Errorf("registered moderation projection changed: %s %s", pin.path, pin.signature)
		}
	}
}

func TestModerationProjectionRegistrationRejectsChanges(t *testing.T) {
	files := os.DirFS("../..")
	pin := moderationProjectionPins[0]
	source := readSignalGuardFile(t, files, pin.path)
	original := caseBatchDeclaration(source, pin.signature)
	for _, tc := range []struct{ name, before, after string }{
		{"no pending order", "ORDER BY n.created_at, n.id LIMIT", "LIMIT"},
		{"locks recipient too", "FOR UPDATE OF n SKIP LOCKED", "FOR UPDATE SKIP LOCKED"},
		{"wait instead of skip", "SKIP LOCKED", ""},
		{"inactive allowed", " AND a.status='active'", ""},
		{"split execution", "s.pool.Exec", "anotherExecutor.Exec"},
		{"overwrites inbox", "DO NOTHING", "DO UPDATE SET created_at=excluded.created_at"},
		{"moves marker scope", "FROM pending WHERE n.id=pending.id", "FROM pending WHERE n.recipient_id=pending.recipient_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			modified := strings.Replace(original, tc.before, tc.after, 1)
			if modified == original || caseBatchFunctionMatches(strings.Replace(source, original, modified, 1)+"\n/*\n"+original+"\n*/", pin) {
				t.Fatal("the actual registered projection accepted a SQL mutation")
			}
		})
	}
	worker := moderationProjectionPins[1]
	workerSource := readSignalGuardFile(t, files, worker.path)
	original = caseBatchDeclaration(workerSource, worker.signature)
	modified := strings.Replace(original, "s.Queue.Moderation(ctx, BatchSize)", "s.Queue.Moderation(ctx, 1)", 1)
	if modified == original || caseBatchFunctionMatches(strings.Replace(workerSource, original, modified, 1), worker) {
		t.Fatal("the registered worker call accepted a different limit")
	}
}
