package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
)

func TestReplayCiphertextBindsEntireRotation(t *testing.T) {
	key := sha256.Sum256([]byte("DEMO replay encryption test"))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	family, parent, child := NewID(), NewID(), NewID()
	attempt := sha256.Sum256([]byte("DEMO refresh attempt"))
	binding := replayBinding(family, parent, child, attempt[:])
	ciphertext := aead.Seal(nil, nil, []byte("DEMO payload"), binding)
	if _, err := aead.Open(nil, nil, ciphertext, binding); err != nil {
		t.Fatal("matching binding did not decrypt")
	}
	other := NewID()
	for _, mismatched := range [][]byte{
		replayBinding(other, parent, child, attempt[:]),
		replayBinding(family, other, child, attempt[:]),
		replayBinding(family, parent, other, attempt[:]),
		replayBinding(family, parent, child, application.TokenDigest("different attempt")),
	} {
		if _, err := aead.Open(nil, nil, ciphertext, mismatched); err == nil {
			t.Fatal("replay accepted mismatched binding")
		}
	}
}

func TestTokenEncoding(t *testing.T) {
	first, second := Token(), Token()
	raw, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil || len(raw) != 32 || contract.Bearer([]string{"Bearer " + first}).Token() != first || first == second {
		t.Fatal("opaque tokens require 32 bytes and unpadded base64url")
	}
}
