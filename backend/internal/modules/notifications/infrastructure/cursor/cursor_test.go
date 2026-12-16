package cursor

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func legacyCursorFixture() (string, query.Position, [32]byte) {
	id := value.ParseID("11111111-1111-4111-8111-111111111111")
	actor := value.ParseID("22222222-2222-4222-8222-222222222222")
	at := time.Date(2030, 1, 2, 3, 4, 5, 654321000, time.FixedZone("fixture", 7200))
	return "notification-list/v1/" + actor.String(), query.Position{ID: id, CreatedAt: at}, [32]byte{0x42}
}

// Captured with the original cursor codec on a44a047, using synthetic
// IDs, a test key and an offset timestamp at microsecond precision.
func TestLegacyInboxCursor(t *testing.T) {
	file, err := os.ReadFile("testdata/v1-inbox-cursor.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Plaintext, Token string }
	if err := json.Unmarshal(file, &fixture); err != nil {
		t.Fatal(err)
	}
	scope, pos, key := legacyCursorFixture()
	codec, err := New(key)
	if err != nil {
		t.Fatal(err)
	}
	var got query.Position
	if !codec.Decode(scope, fixture.Token, &got) || got.ID != pos.ID || !got.CreatedAt.Equal(pos.CreatedAt) {
		t.Fatal("an existing inbox cursor failed to decode")
	}
	if codec.Decode(scope+"-other", fixture.Token, &got) {
		t.Fatal("the legacy cursor accepted another scope")
	}

	token := codec.Encode(scope, pos)
	encrypted, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || token == "" {
		t.Fatal("the new cursor framing changed")
	}
	plain, err := codec.cursor.Open(nil, nil, encrypted, []byte(scope))
	if err != nil || string(plain) != fixture.Plaintext {
		t.Fatal("the new cursor JSON or associated scope changed")
	}
}
