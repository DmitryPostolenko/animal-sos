package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func replayBinding(family, parent, child value.ID, attempt []byte) []byte {
	binding := make([]byte, 0, 3*16+32)
	binding = append(binding, family.Bytes[:]...)
	binding = append(binding, parent.Bytes[:]...)
	binding = append(binding, child.Bytes[:]...)
	return append(binding, attempt...)
}

type Replay struct{ aead cipher.AEAD }

func NewReplay(key [32]byte) (Replay, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return Replay{}, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return Replay{aead: aead}, err
}

func (r Replay) Seal(pair command.SessionPair, b command.Binding) ([]byte, error) {
	body, err := json.Marshal(pair)
	if err != nil {
		return nil, err
	}
	return r.aead.Seal(nil, nil, body, replayBinding(b.Family, b.Parent, b.Child, b.Attempt)), nil
}

func (r Replay) Open(data []byte, b command.Binding) (command.SessionPair, error) {
	body, err := r.aead.Open(nil, nil, data, replayBinding(b.Family, b.Parent, b.Child, b.Attempt))
	if err != nil {
		return command.SessionPair{}, err
	}
	var result command.SessionPair
	if err = json.Unmarshal(body, &result); err != nil {
		return command.SessionPair{}, err
	}
	return result, nil
}
