package deletion

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func journalTestID(s string) pgtype.UUID {
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		panic(err)
	}
	return id
}

func TestJournalPersistsAuthenticatedImmutableRecords(t *testing.T) {
	root := filepath.Join(t.TempDir(), "journal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	key := [32]byte{1, 2, 3}
	journal, err := OpenJournal(root, key)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.November, 25, 12, 0, 0, 0, time.UTC)
	job := journalTestID("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	account := journalTestID("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	revocation := JournalRecord{Version: 1, ID: account, Kind: "revoke_mobile_family", Target: account, At: at}
	request := JournalRecord{Version: 1, ID: job, Kind: "delete_account", Target: account, Job: job, At: at.Add(time.Minute)}
	for _, record := range []JournalRecord{request, revocation, request} {
		if err = journal.Write(record); err != nil {
			t.Fatal(err)
		}
	}
	records, err := journal.Records()
	if err != nil || len(records) != 2 || records[0] != revocation || records[1] != request {
		t.Fatalf("wrong journal ordering or retry behavior: %v", err)
	}
	conflict := request
	conflict.At = at
	if err = journal.Write(conflict); err == nil {
		t.Fatal("valid but contradictory journal entry replaced its predecessor")
	}
	path := filepath.Join(root, job.String()+".record")
	ciphertext, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ciphertext, []byte(account.String())) || bytes.Contains(ciphertext, []byte(request.Kind)) {
		t.Fatal("record content was persisted in plaintext")
	}
	wrongKey, err := OpenJournal(root, [32]byte{3, 2, 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = wrongKey.Records(); err == nil {
		t.Fatal("wrong key authenticated the journal")
	}
	ciphertext[len(ciphertext)/2] ^= 1
	if err = os.WriteFile(path, ciphertext, 0600); err != nil {
		t.Fatal(err)
	}
	if after, err := journal.Records(); err == nil || after != nil {
		t.Fatal("corrupted journal returned a partial recovery list")
	}
}
