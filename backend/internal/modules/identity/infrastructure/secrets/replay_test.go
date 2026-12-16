package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func syntheticReplay() (command.SessionPair, command.Binding, [32]byte) {
	pair := command.SessionPair{
		AccessToken: "DEMO <non-credential>\u2028", AccessExpiresAt: time.Date(2030, 1, 2, 3, 4, 5, 654321000, time.UTC),
		RefreshToken: "DEMO-not-a-token", RefreshExpiresAt: time.Date(2030, 2, 2, 3, 4, 5, 123000, time.FixedZone("fixture", 7200)),
	}
	attempt := sha256.Sum256([]byte("DEMO Identity replay fixture attempt"))
	binding := command.Binding{
		Family:  value.ParseID("11111111-1111-4111-8111-111111111111"),
		Parent:  value.ParseID("22222222-2222-4222-8222-222222222222"),
		Child:   value.ParseID("33333333-3333-4333-8333-333333333333"),
		Attempt: attempt[:],
	}
	return pair, binding, sha256.Sum256([]byte("DEMO Identity replay fixture key"))
}

// Captured with the original Replay.Seal on 3b641c4. The key, IDs and
// non-credential strings are synthetic and are not used by any runtime.
func TestLegacyIdentityReplayEnvelope(t *testing.T) {
	file, err := os.ReadFile("testdata/v1-replay.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Plaintext, Ciphertext string }
	if err := json.Unmarshal(file, &fixture); err != nil {
		t.Fatal(err)
	}
	pair, binding, key := syntheticReplay()
	replay, err := NewReplay(key)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := base64.RawStdEncoding.DecodeString(fixture.Ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := replay.Open(legacy, binding)
	if err != nil || opened.AccessToken != pair.AccessToken || opened.RefreshToken != pair.RefreshToken ||
		!opened.AccessExpiresAt.Equal(pair.AccessExpiresAt) || !opened.RefreshExpiresAt.Equal(pair.RefreshExpiresAt) {
		t.Fatal("original replay no longer decodes")
	}

	sealed, err := replay.Seal(pair, binding)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		t.Fatal(err)
	}
	original, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	// The original binding is the three IDs, then the original attempt.
	aad := append([]byte{}, binding.Family.Bytes[:]...)
	aad = append(aad, binding.Parent.Bytes[:]...)
	aad = append(aad, binding.Child.Bytes[:]...)
	aad = append(aad, binding.Attempt...)
	body, err := original.Open(nil, nil, sealed, aad)
	if err != nil || string(body) != fixture.Plaintext {
		t.Fatal("new replay no longer matches the original JSON and envelope")
	}
}
