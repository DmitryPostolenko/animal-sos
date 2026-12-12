package cryptoimpl

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
)

const maxCursorLength = 1024

type Cursor struct{ cursor cipher.AEAD }

func NewCursor(key []byte) (Cursor, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return Cursor{}, err
	}
	cursor, err := cipher.NewGCMWithRandomNonce(block)
	return Cursor{cursor}, err
}

// The scope binds the route, current grant or normalized search filters. It
// is authenticated alongside the position and never included in the token.
func (s Cursor) Encode(scope string, value any) string {
	payload, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(s.cursor.Seal(nil, nil, payload, []byte(scope)))
}

func (s Cursor) Decode(scope, raw string, out any) bool {
	if len(raw) == 0 || len(raw) > maxCursorLength {
		return false
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(data) != raw {
		return false
	}
	payload, err := s.cursor.Open(nil, nil, data, []byte(scope))
	return err == nil && json.Unmarshal(payload, out) == nil
}

func Digests(key [32]byte) application.Digest {
	return func(purpose string, data []byte) []byte {
		mac := hmac.New(sha256.New, key[:])
		mac.Write([]byte(purpose + "\x00"))
		mac.Write(data)
		return mac.Sum(nil)
	}
}
