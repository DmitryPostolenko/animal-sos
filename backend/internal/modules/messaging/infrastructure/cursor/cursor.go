package cursor

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Keep the persisted position format independent of application field tags.
type payload struct {
	Time *time.Time `json:"sent_at"`
	ID   value.ID   `json:"id"`
}

type Codec struct{ cipher cipher.AEAD }

func New(key [32]byte) (Codec, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return Codec{}, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return Codec{cipher: aead}, err
}

func (c Codec) Encode(scope string, position query.Position) (string, error) {
	data, err := json.Marshal(payload(position))
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(c.cipher.Seal(nil, nil, data, []byte(scope))), nil
}

func (c Codec) Decode(scope, raw string) (query.Position, error) {
	if len(raw) > 1024 {
		return query.Position{}, contract.ErrInvalidCursor
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(data) != raw {
		return query.Position{}, contract.ErrInvalidCursor
	}
	plain, err := c.cipher.Open(nil, nil, data, []byte(scope))
	if err != nil {
		return query.Position{}, contract.ErrInvalidCursor
	}
	var result payload
	if err := json.Unmarshal(plain, &result); err != nil || (result.Time != nil) != result.ID.Valid {
		return query.Position{}, contract.ErrInvalidCursor
	}
	return query.Position(result), nil
}
