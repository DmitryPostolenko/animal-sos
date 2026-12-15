package architecture

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

const (
	signalQueryName   = "RecordOperatorSignal"
	signalQueryFile   = "db/queries/case_response.sql"
	signalQuerySource = signalQueryFile + ":" + signalQueryName
	signalRawSHA      = "cf1006e23570318201cdf445298db4214c9ee4c7c875cfd6f7a7d481bf60a02c"
	signalSQLSHA      = "3f6a3ffa145cb12a63681be9de05980f093287915de183c97164e869bfd0d4ba"
	signalExecSQLSHA  = "a1c3affe2af0b2737bbd3fd32782eefaf90d25010600c9ea31ec8ba70b90f5a0"
	signalExecGoSHA   = "4a1c56342c5689951d667d71391a66268ee8b0b97c6c60f109980c0bac3368f7"
	signalMarker      = "-- name: RecordOperatorSignal :exec\n"
	inboxTable        = "in_app_notifications"
	reciprocalStart   = "<!-- operator-signal-reciprocity:start -->"
	reciprocalEnd     = "<!-- operator-signal-reciprocity:end -->"
)

var signalInboxSite = writeSite{
	"internal/modules/cases/internal/infrastructure/postgres/outbox_signal.go",
	"OutboxDelivery.Signal", signalQuerySource, "call", inboxTable, "INSERT", signalSQLSHA,
}

func inspectSignalInboxSQL(source string) ([]sqlWrite, string) {
	return boundedSQLWrites(source, []string{inboxTable})
}

func TestOperatorSignalReciprocity(t *testing.T) {
	files := os.DirFS("../..")
	canonical := readSignalGuardFile(t, files, signalQueryFile)
	generated := readSignalGuardFile(t, files, "internal/generated/sqlc/case_response.sql.go")
	if err := signalStatementError(canonical, generated); err != nil {
		t.Fatal(err)
	}
	inventory := readSignalGuardFile(t, os.DirFS("."), "testdata/context-ownership.md")
	owners, err := contextOwners(inventory)
	if err != nil {
		t.Fatal(err)
	}
	if owners[inboxTable] != "delivery" || owners["operator_tasks"] != "rescue" || owners["case_events"] != "rescue" {
		t.Fatal("operator signal ownership must stay Rescue for task/event and Delivery for inbox")
	}
	ledger := readSignalGuardFile(t, os.DirFS("."), "testdata/operator-signal-reciprocity.md")
	agreement, err := boundedWriteExceptions(ledger, reciprocalStart, reciprocalEnd, []string{inboxTable})
	if err != nil {
		t.Fatal(err)
	}
	if len(agreement) != 1 || agreement[signalInboxSite] != 1 {
		t.Fatal("only the recorded reciprocal operator signal call may write the Rescue-side inbox")
	}
	queries, err := boundedCanonicalQueries(files, inspectSignalInboxSQL)
	if err != nil {
		t.Fatal(err)
	}
	sites, err := productionBoundedWriteSites(t.Context(), queries, inspectSignalInboxSQL)
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range signalReciprocalIssues(sites, agreement) {
		t.Error(issue)
	}
}

func readSignalGuardFile(t *testing.T, files fs.FS, path string) string {
	t.Helper()
	data, err := fs.ReadFile(files, path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func signalReciprocalIssues(sites, agreement map[writeSite]int) []string {
	var out []string
	for site, count := range sites {
		// All static inbox mutations in Rescue are watched; outside Rescue,
		// only use of this exact canonical query is watched by this guard.
		if !rescueWriteFile(site.file) && site.source != signalQuerySource {
			continue
		}
		if allowed := agreement[site]; allowed == 0 || count != allowed {
			out = append(out, fmt.Sprintf("unapproved reciprocal inbox write: %s (count %d)", site, count))
		}
	}
	for site, count := range agreement {
		if sites[site] != count {
			out = append(out, "required reciprocal inbox write missing or changed: "+site.String())
		}
	}
	slices.Sort(out)
	return out
}

func signalStatementError(canonical, generated string) error {
	_, after, found := strings.Cut(canonical, signalMarker)
	statement, _, next := strings.Cut(after, "-- name:")
	statement = strings.TrimSpace(statement)
	if !found || !next || strings.Count(canonical, signalMarker) != 1 || signalDigest(statement) != signalRawSHA {
		return fmt.Errorf("canonical operator signal statement bytes drifted")
	}
	var semicolons int
	tokens := sqlTokens(statement)
	for _, token := range tokens {
		if token.text == ";" {
			semicolons++
		}
	}
	legs, hash := boundedSQLWrites(statement, []string{"operator_tasks", "case_events", inboxTable})
	want := []sqlWrite{{"operator_tasks", "INSERT"}, {"case_events", "INSERT"}, {inboxTable, "INSERT"}}
	if semicolons != 1 || tokens[len(tokens)-1].text != ";" || !slices.Equal(legs, want) || hash != signalSQLSHA {
		return fmt.Errorf("operator signal must stay one INSERT statement with both returning legs")
	}
	const quote = "`"
	_, query, found := strings.Cut(generated, "const recordOperatorSignal = "+quote)
	query, _, end := strings.Cut(query, quote)
	if !found || !end || signalDigest(query) != signalExecSQLSHA {
		return fmt.Errorf("executed operator signal SQL bytes drifted")
	}
	_, method, found := strings.Cut(generated, "func (q *Queries) RecordOperatorSignal")
	method, _, end = strings.Cut(method, "\n}")
	if !found || !end || signalDigest(method+"\n}") != signalExecGoSHA {
		return fmt.Errorf("generated operator signal executor or parameter order drifted")
	}
	return nil
}

func signalDigest(source string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(source)))
}

func TestOperatorSignalReciprocityNegativeSites(t *testing.T) {
	approved := map[writeSite]int{signalInboxSite: 1}
	extra := signalInboxSite
	extra.file = "internal/modules/notifications/internal/infrastructure/postgres/response.go"
	extra.scope = "Delivery.Signal"
	inline := signalInboxSite
	inline.scope, inline.source, inline.use = "Other.Write", "inline", "argument:Exec"
	borrowed := signalInboxSite
	borrowed.use = "method-reference"
	mutated := signalInboxSite
	mutated.hash = strings.Repeat("f", 64)
	native := inline
	native.file = extra.file
	for _, tc := range []struct {
		name  string
		sites map[writeSite]int
		ok    bool
	}{
		{"exact", map[writeSite]int{signalInboxSite: 1, native: 1}, true},
		{"extra generated caller in Delivery", map[writeSite]int{signalInboxSite: 1, extra: 1}, false},
		{"same-looking raw statement in Rescue", map[writeSite]int{signalInboxSite: 1, inline: 1}, false},
		{"same name is not enough", nil, false},
		{"missing original direct call", map[writeSite]int{borrowed: 1}, false},
		{"changed statement hash", map[writeSite]int{mutated: 1}, false},
		{"duplicated same scope", map[writeSite]int{signalInboxSite: 2}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if issues := signalReciprocalIssues(tc.sites, approved); (len(issues) == 0) != tc.ok {
				t.Fatalf("unexpected reciprocal gate: %v", issues)
			}
		})
	}
}

func TestOperatorSignalReciprocityStatementDrift(t *testing.T) {
	files := os.DirFS("../..")
	canonical := readSignalGuardFile(t, files, signalQueryFile)
	generated := readSignalGuardFile(t, files, "internal/generated/sqlc/case_response.sql.go")
	for _, tc := range []struct{ name, sql, goSource string }{
		{"extra SQL statement", strings.Replace(canonical, "WHERE e.type IN ('no_candidates', 'no_response');", "WHERE e.type IN ('no_candidates', 'no_response'); DELETE FROM public.in_app_notifications;", 1), generated},
		{"foreign recipient", strings.Replace(canonical, "c.author_id", "c.id", 1), generated},
		{"generated SQL drift", canonical, strings.Replace(generated, "SELECT e.id, c.id, c.author_id, e.type", "SELECT e.id, c.id, c.id, e.type", 1)},
		{"generated parameter order", canonical, strings.Replace(generated, "arg.Kind, arg.DueAt, arg.CaseID", "arg.Kind, arg.CaseID, arg.DueAt", 1)},
	} {
		if err := signalStatementError(tc.sql, tc.goSource); err == nil {
			t.Errorf("accepted %s", tc.name)
		}
	}
}
