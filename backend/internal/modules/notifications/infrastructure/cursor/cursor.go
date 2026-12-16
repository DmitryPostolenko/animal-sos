package cursor

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const maxCursorLength = 1024

// pagePosition is the stored v1 cursor shape, not an HTTP response.
type pagePosition struct {
	ID        value.ID  `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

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
func (s Codec) Encode(scope string, pos query.Position) string {
	payload, err := json.Marshal(pagePosition(pos))
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(s.cursor.Seal(nil, nil, payload, []byte(scope)))
}

func (s Codec) Decode(scope, raw string, out *query.Position) bool {
	if len(raw) == 0 || len(raw) > maxCursorLength {
		return false
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(data) != raw {
		return false
	}
	payload, err := s.cursor.Open(nil, nil, data, []byte(scope))
	var pos pagePosition
	if err != nil || json.Unmarshal(payload, &pos) != nil {
		return false
	}
	*out = query.Position(pos)
	return true
}
