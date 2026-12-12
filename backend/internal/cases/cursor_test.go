package cases

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestCaseCursorAuthenticatesPositionAndScope(t *testing.T) {
	s := &Handler{}
	var err error
	s.cursor, err = newCaseCursor(s.digest("case-cursor-key-v1", nil))
	if err != nil {
		t.Fatal(err)
	}
	const scope = "cases/events/demo/reported"
	const demoPosition = "demo position"
	first := s.encodeCursor(scope, demoPosition)
	second := s.encodeCursor(scope, demoPosition)
	if first == "" || first == second {
		t.Fatal("expected independently authenticated tokens for each cursor")
	}
	wire, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil || bytes.Contains(wire, []byte(demoPosition)) {
		t.Fatal("position was not encoded as an opaque token")
	}

	var decoded string
	if !s.decodeCursor(scope, first, &decoded) || decoded != demoPosition {
		t.Fatal("cursor did not recover the position")
	}
	if s.decodeCursor("cases/events/demo/safe", first, &decoded) {
		t.Fatal("cursor survived a grant change")
	}
	wire[len(wire)-1] ^= 1
	if s.decodeCursor(scope, base64.RawURLEncoding.EncodeToString(wire), &decoded) {
		t.Fatal("cursor accepted a modified position or tag")
	}
}
