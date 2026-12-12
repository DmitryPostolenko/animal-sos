package transport

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/cryptoimpl"
)

func TestCaseCursorAuthenticatesPositionAndScope(t *testing.T) {
	s, err := cryptoimpl.NewCursor(cryptoimpl.Digests([32]byte{})("case-cursor-key-v1", nil))
	if err != nil {
		t.Fatal(err)
	}
	const scope = "cases/events/demo/reported"
	const demoPosition = "demo position"
	first := s.Encode(scope, demoPosition)
	second := s.Encode(scope, demoPosition)
	if first == "" || first == second {
		t.Fatal("expected independently authenticated tokens for each cursor")
	}
	wire, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil || bytes.Contains(wire, []byte(demoPosition)) {
		t.Fatal("position was not encoded as an opaque token")
	}

	var decoded string
	if !s.Decode(scope, first, &decoded) || decoded != demoPosition {
		t.Fatal("cursor did not recover the position")
	}
	if s.Decode("cases/events/demo/safe", first, &decoded) {
		t.Fatal("cursor survived a grant change")
	}
	wire[len(wire)-1] ^= 1
	if s.Decode(scope, base64.RawURLEncoding.EncodeToString(wire), &decoded) {
		t.Fatal("cursor accepted a modified position or tag")
	}
}
