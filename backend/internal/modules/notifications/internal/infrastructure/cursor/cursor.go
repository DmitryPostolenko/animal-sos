package cursor

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
)

const maxCursorLength = 1024

type Codec struct{ cursor cipher.AEAD }

func New(key [32]byte) (Codec, error) {
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte("case-cursor-key-v1\x00"))
	c, err := newCaseCursor(mac.Sum(nil))
	return Codec{cursor: c}, err
}

func newCaseCursor(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// The scope binds the route, current grant or normalized search filters. It
// is authenticated alongside the position and never included in the token.
func (s Codec) Encode(scope string, value any) string {
	payload, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(s.cursor.Seal(nil, nil, payload, []byte(scope)))
}

func (s Codec) Decode(scope, raw string, out any) bool {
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
