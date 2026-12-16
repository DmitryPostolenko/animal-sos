package architecture

import (
	"os"
	"strings"
	"testing"
)

// This pins the named mixed operation, not a global claim about media writes.
const trackMediaSQLFile = "internal/modules/deletion/internal/infrastructure/postgres/request_sql.go"

var trackMediaRegistration = []caseBatchFunction{
	{trackMediaSQLFile, "trackObjects", "7f64de85d1641fd797f033feae7e8c199d2edce2949266d999eed3729a6c4540"},
	{"internal/modules/deletion/internal/infrastructure/postgres/intake.go", "(s Store) TrackMedia", "0c96e0f89daf9b42e591e0787fe05cbbbba25a505154f6cf63df9953af48dcaa"},
}

func TestTrackMediaMixedStatementRegistration(t *testing.T) {
	files := os.DirFS("../..")
	for _, pin := range trackMediaRegistration {
		source := readSignalGuardFile(t, files, pin.path)
		if !caseBatchFunctionMatches(source, pin) {
			t.Errorf("registered TrackMedia mixed write changed: %s %s", pin.path, pin.signature)
		}
	}
}

func TestTrackMediaRegistrationRejectsChanges(t *testing.T) {
	files := os.DirFS("../..")
	for _, tc := range []struct {
		name, before, after string
	}{
		{"not returned-only", "FROM tracked WHERE o.object_key=tracked.object_key", "FROM public.deletion_job_objects tracked WHERE o.object_key=tracked.object_key"},
		{"wrong clock", "least(o.delete_after,clock_timestamp())", "least(o.delete_after,statement_timestamp())"},
		{"dedup moved", "UNION", "UNION ALL"},
		{"split execution", "return tx.Exec", "return anotherTransaction.Exec"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pin := trackMediaRegistration[0]
			source := readSignalGuardFile(t, files, pin.path)
			original := caseBatchDeclaration(source, pin.signature)
			modified := strings.Replace(original, tc.before, tc.after, 1)
			if modified == original || caseBatchFunctionMatches(strings.Replace(source, original, modified, 1)+"\n/*\n"+original+"\n*/", pin) {
				t.Fatal("registered ownership invariant accepted a changed declaration")
			}
		})
	}
	pin := trackMediaRegistration[1]
	source := readSignalGuardFile(t, files, pin.path)
	original := caseBatchDeclaration(source, pin.signature)
	modified := strings.Replace(original, "pgtype.UUID(account), pgtype.UUID(incident)", "pgtype.UUID(incident), pgtype.UUID(account)", 1)
	if modified == original || caseBatchFunctionMatches(strings.Replace(source, original, modified, 1), pin) {
		t.Fatal("registered owner binding accepted transposed targets")
	}
}
