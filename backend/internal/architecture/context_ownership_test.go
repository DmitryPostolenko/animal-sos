package architecture

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const ownershipStart = "<!-- ownership-inventory:start -->"
const ownershipEnd = "<!-- ownership-inventory:end -->"

var ownershipRow = regexp.MustCompile("^[|][ \\t]+`([a-z][a-z0-9_]*)`[ \\t]+[|][ \\t]+([a-z]+)[ \\t]+[|]$")

// Match the repository's canonical declaration, not arbitrary SQL or live state.
var publicTableCreation = regexp.MustCompile(`(?im)^[\t ]*CREATE[\t ]+TABLE[\t ]+public\.([a-z][a-z0-9_]*)[\t ]*\(`)

func TestContextOwnershipInventory(t *testing.T) {
	inventory, err := os.ReadFile("testdata/context-ownership.md")
	if err != nil {
		t.Fatal(err)
	}
	owners, err := contextOwners(string(inventory))
	if err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob("../../db/migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string]bool{}
	for _, path := range paths {
		migration, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range publicTableCreation.FindAllStringSubmatch(string(migration), -1) {
			tables[match[1]] = true
		}
	}
	if len(tables) == 0 {
		t.Fatal("no public table declarations found")
	}
	for _, issue := range contextOwnershipDiff(tables, owners) {
		t.Error(issue)
	}
}

func contextOwners(doc string) (map[string]string, error) {
	if strings.Count(doc, ownershipStart) != 1 || strings.Count(doc, ownershipEnd) != 1 {
		return nil, fmt.Errorf("expected one marked ownership inventory")
	}
	_, after, _ := strings.Cut(doc, ownershipStart)
	body, _, found := strings.Cut(after, ownershipEnd)
	if !found {
		return nil, fmt.Errorf("ownership inventory markers are out of order")
	}
	owners := map[string]string{}
	allowed := []string{"rescue", "participants", "moderation", "geo", "delivery", "workforce", "erasure"}
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "| Table | Owner |" ||
		strings.TrimSpace(lines[1]) != "| --- | --- |" {
		return nil, fmt.Errorf("expected the Table and Owner header and at least one row")
	}
	for _, line := range lines[2:] {
		match := ownershipRow.FindStringSubmatch(strings.TrimSpace(line))
		if len(match) != 3 {
			return nil, fmt.Errorf("malformed ownership row %q", line)
		}
		table, owner := match[1], match[2]
		if !slices.Contains(allowed, owner) {
			return nil, fmt.Errorf("unknown owner %q for table %q", owner, table)
		}
		if _, exists := owners[table]; exists {
			return nil, fmt.Errorf("duplicate owner row for table %q", table)
		}
		owners[table] = owner
	}
	return owners, nil
}

func contextOwnershipDiff(tables map[string]bool, owners map[string]string) []string {
	var issues []string
	for table := range tables {
		if owners[table] == "" {
			issues = append(issues, "no declared owner for public."+table)
		}
	}
	for table := range owners {
		if !tables[table] {
			issues = append(issues, "no public CREATE TABLE declaration for "+table)
		}
	}
	slices.Sort(issues)
	return issues
}

func TestContextOwnershipInventoryRejectsInvalidEntries(t *testing.T) {
	for _, tc := range []struct {
		name, rows, want string
	}{
		{"duplicate", "| `cases` | rescue |\n| `cases` | moderation |", "duplicate owner"},
		{"unknown owner", "| `cases` | staff |", "unknown owner"},
		{"malformed", "| cases | rescue |", "malformed ownership"},
		{"empty", "", "at least one row"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := contextOwners(ownershipStart + "\n| Table | Owner |\n| --- | --- |\n" + tc.rows + "\n" + ownershipEnd)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, expected %q", err, tc.want)
			}
		})
	}
	issues := contextOwnershipDiff(map[string]bool{"cases": true}, map[string]string{"other": "rescue"})
	want := []string{"no declared owner for public.cases", "no public CREATE TABLE declaration for other"}
	if !slices.Equal(issues, want) {
		t.Fatalf("got %v, expected %v", issues, want)
	}
}
