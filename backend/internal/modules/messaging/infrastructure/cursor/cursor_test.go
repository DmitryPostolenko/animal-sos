package cursor

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Pin the pre-migration payload independently of the current application type.
// Test both directions: clients can resume after an upgrade or a rollback.
func TestPositionWireCompatibility(t *testing.T) {
	codec, err := New([32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	const scope = "case-messages/after/DEMO"
	at := time.Date(2026, 12, 16, 11, 12, 13, 123456000, time.UTC)
	id := value.ParseID("11111111-1111-4111-8111-111111111111")
	for _, tc := range []struct {
		position query.Position
		payload  string
	}{
		{query.Position{}, `{"sent_at":null,"id":null}`},
		{query.Position{Time: &at, ID: id}, `{"sent_at":"2026-12-16T11:12:13.123456Z","id":"11111111-1111-4111-8111-111111111111"}`},
	} {
		old := base64.RawURLEncoding.EncodeToString(codec.cipher.Seal(nil, nil, []byte(tc.payload), []byte(scope)))
		decoded, err := codec.Decode(scope, old)
		if err != nil || decoded.ID != tc.position.ID || (decoded.Time == nil) != (tc.position.Time == nil) ||
			(decoded.Time != nil && !decoded.Time.Equal(*tc.position.Time)) {
			t.Fatal("cannot resume a legacy cursor")
		}
		if _, err := codec.Decode("other", old); !errors.Is(err, contract.ErrInvalidCursor) {
			t.Fatal("cursor no longer bound to scope")
		}
		raw, err := codec.Encode(scope, tc.position)
		if err != nil {
			t.Fatal(err)
		}
		data, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		got, err := codec.cipher.Open(nil, nil, data, []byte(scope))
		if err != nil || string(got) != tc.payload {
			t.Fatal("new cursor format would break rollback")
		}
	}
}
