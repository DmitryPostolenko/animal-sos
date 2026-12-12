package value

import (
	"encoding/json"
	"testing"
)

func TestID(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"null", "null"},
		{`"00000000-0000-0000-0000-000000000000"`, `"00000000-0000-0000-0000-000000000000"`},
		{`"0F2a1e31-0001-4000-a201-00000000ABCD"`, `"0f2a1e31-0001-4000-a201-00000000abcd"`},
	} {
		var id ID
		if err := json.Unmarshal([]byte(tc.raw), &id); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(id)
		if err != nil || string(raw) != tc.want {
			t.Fatalf("got %s", raw)
		}
	}
	for _, bad := range []string{"", "bad", "00000000000000000000000000000000", "00000000-0000-0000-0000-z00000000000", "--------0000-0000-0000-000000000000"} {
		if ParseID(bad).Valid {
			t.Fatal("accepted malformed input")
		}
	}
}
