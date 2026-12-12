package cursor

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Codec struct{ Key [32]byte }

func (s Codec) Decode(binding, rawValue string) (value.ID, bool) {
	var id value.ID
	if value := rawValue; value != "" {
		if len(value) != base64.RawURLEncoding.EncodedLen(16+sha256.Size) {
			return id, false
		}
		raw, err := base64.RawURLEncoding.Strict().DecodeString(value)
		if err != nil || len(raw) != 16+sha256.Size || !hmac.Equal(raw[16:], s.cursorMAC(binding, raw[:16])) {
			return id, false
		}
		copy(id.Bytes[:], raw[:16])
		id.Valid = true
	}

	return id, true
}

func (s Codec) Encode(binding string, id value.ID) *string {
	raw := append(id.Bytes[:], s.cursorMAC(binding, id.Bytes[:])...)
	value := base64.RawURLEncoding.EncodeToString(raw)
	return &value
}

func (s Codec) cursorMAC(binding string, id []byte) []byte {
	mac := hmac.New(sha256.New, s.Key[:])
	mac.Write([]byte("public-geo-cursor\x00" + binding + "\x00"))
	mac.Write(id)
	return mac.Sum(nil)
}
