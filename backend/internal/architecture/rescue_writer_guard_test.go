package architecture

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type canonicalWrite struct {
	source, hash string
	writes       []sqlWrite
}

type writeSite struct{ file, scope, source, use, table, verb, hash string }

func (s writeSite) String() string {
	return fmt.Sprintf("%s:%s %s %s via %s (%s) [%s]", s.file, s.scope, s.verb, s.table, s.source, s.use, s.hash)
}

func TestRescueTableWriterOwnership(t *testing.T) {
	physical, err := os.ReadFile("testdata/context-ownership.md")
	if err != nil {
		t.Fatal(err)
	}
	owners, err := contextOwners(string(physical))
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range rescueTables {
		if owners[table] != "rescue" {
			t.Fatalf("public.%s must be assigned to Rescue for this guard, inventory says %q", table, owners[table])
		}
	}
	queries, err := rescueCanonicalQueries(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for name := range queries {
		names = append(names, name)
	}
	slices.Sort(names)
	t.Logf("%d canonical mutators: %v", len(names), names)

	sites, err := productionRescueSites(t.Context(), queries)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile("testdata/rescue-write-exceptions.md")
	if err != nil {
		t.Fatal(err)
	}
	exceptions, err := rescueExceptions(string(doc))
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range rescueWriterIssues(sites, exceptions) {
		t.Error(issue)
	}
	uses := map[string]int{}
	var rescueCount, foreignCount int
	for site, count := range sites {
		uses[site.source] += count
		if rescueWriteFile(site.file) {
			rescueCount += count
		} else {
			foreignCount += count
		}
	}
	for _, name := range names {
		query := queries[name]
		t.Logf("%s: %d generated write sites", query.source, uses[query.source])
	}
	t.Logf("Rescue write sites: %d; foreign write sites: %d", rescueCount, foreignCount)
}

var sqlcHeader = regexp.MustCompile(`(?m)^[\t ]*--[\t ]*name:[\t ]+([A-Za-z_][A-Za-z0-9_]*)[\t ]+:[a-z]+[^\n]*\n`)
var sqlcRescueGoName = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)

func rescueCanonicalQueries(files fs.FS) (map[string]canonicalWrite, error) {
	return boundedCanonicalQueries(files, rescueSQL)
}

func boundedCanonicalQueries(files fs.FS, inspect sqlWriteInspector) (map[string]canonicalWrite, error) {
	const dir = "db/queries"
	paths, err := fs.Glob(files, dir+"/*.sql")
	if err != nil {
		return nil, err
	}
	out := map[string]canonicalWrite{}
	for _, path := range paths {
		body, err := fs.ReadFile(files, path)
		if err != nil {
			return nil, err
		}
		text := string(body)
		markers := sqlcHeader.FindAllStringSubmatchIndex(text, -1)
		for i, marker := range markers {
			end := len(text)
			if i+1 < len(markers) {
				end = markers[i+1][0]
			}
			writes, hash := inspect(text[marker[1]:end])
			if len(writes) == 0 {
				continue
			}
			name := text[marker[2]:marker[3]]
			if !sqlcRescueGoName.MatchString(name) {
				return nil, fmt.Errorf("Rescue mutator %s in %s must use its exact exported Go method name", name, path)
			}
			if _, found := out[name]; found {
				return nil, fmt.Errorf("duplicate canonical mutator %s at %s", name, path)
			}
			out[name] = canonicalWrite{path + ":" + name, hash, writes}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no canonical mutators in %s; verify the read-only SQL mount", dir)
	}
	return out, nil
}

func rescueWriteFile(path string) bool {
	// Package/import rules still apply within each capability. These are
	// today's filesystem roots for the single Rescue context, not exemptions.
	for _, module := range []string{"cases", "messaging", "media"} {
		if strings.HasPrefix(path, "internal/modules/"+module+"/") {
			return true
		}
	}
	return false
}

func rescueWriterIssues(sites, exceptions map[writeSite]int) []string {
	var issues []string
	for site, count := range sites {
		if rescueWriteFile(site.file) {
			continue
		}
		switch allowed := exceptions[site]; {
		case allowed == 0:
			issues = append(issues, fmt.Sprintf("foreign write: %s (count %d); use the Rescue contract", site, count))
		case count != allowed:
			issues = append(issues, fmt.Sprintf("exception count for %s: count %d, allowed %d", site, count, allowed))
		}
	}
	for site := range exceptions {
		if sites[site] == 0 || rescueWriteFile(site.file) {
			issues = append(issues, "stale exception: "+site.String())
		}
	}
	slices.Sort(issues)
	return issues
}

const rescueExceptionsStart = "<!-- rescue-write-exceptions:start -->"
const rescueExceptionsEnd = "<!-- rescue-write-exceptions:end -->"
const rescueExceptionsHeader = "| Go file | Scope | SQL source | Use | Table | Verb | SHA-256 | Count | Reason | Retire with | Behavioral evidence |"

var rescueSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func rescueExceptions(doc string) (map[writeSite]int, error) {
	return boundedWriteExceptions(doc, rescueExceptionsStart, rescueExceptionsEnd, rescueTables)
}

func boundedWriteExceptions(doc, start, end string, tables []string) (map[writeSite]int, error) {
	if strings.Count(doc, start) != 1 || strings.Count(doc, end) != 1 {
		return nil, fmt.Errorf("expected one marked Rescue write exception inventory")
	}
	_, after, _ := strings.Cut(doc, start)
	body, _, ok := strings.Cut(after, end)
	if !ok {
		return nil, fmt.Errorf("Rescue write exception markers are out of order")
	}
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) < 2 || lines[0] != rescueExceptionsHeader ||
		lines[1] != "| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |" {
		return nil, fmt.Errorf("invalid Rescue write exception header")
	}
	out := map[writeSite]int{}
	for _, line := range lines[2:] {
		cols := strings.Split(line, "|")
		if len(cols) != 13 || cols[0] != "" || cols[12] != "" {
			return nil, fmt.Errorf("invalid Rescue write exception row: %s", line)
		}
		for i := 1; i <= 8; i++ {
			cell := strings.TrimSpace(cols[i])
			if len(cell) < 3 || cell[0] != '`' || cell[len(cell)-1] != '`' {
				return nil, fmt.Errorf("invalid Rescue machine field %q", cell)
			}
			cols[i] = cell[1 : len(cell)-1]
		}
		site := writeSite{cols[1], cols[2], cols[3], cols[4], cols[5], cols[6], cols[7]}
		count, err := strconv.Atoi(cols[8])
		if err != nil || count <= 0 || !rescueSHA256.MatchString(site.hash) ||
			!directDebtUse(site) ||
			!slices.Contains(tables, site.table) || !slices.Contains([]string{"INSERT", "UPDATE", "DELETE"}, site.verb) ||
			!strings.HasPrefix(site.file, "internal/") || filepath.ToSlash(filepath.Clean(site.file)) != site.file ||
			strings.TrimSpace(cols[9]) == "" || strings.TrimSpace(cols[10]) == "" || strings.TrimSpace(cols[11]) == "" {
			return nil, fmt.Errorf("invalid Rescue write exception row: %s", line)
		}
		if _, exists := out[site]; exists {
			return nil, fmt.Errorf("duplicate Rescue write exception %s", site)
		}
		out[site] = count
	}
	return out, nil
}

func directDebtUse(site writeSite) bool {
	if site.source == "inline" {
		return strings.HasPrefix(site.use, "argument:") && len(site.use) > len("argument:")
	}
	return strings.HasPrefix(site.source, "db/queries/") && site.use == "call"
}
