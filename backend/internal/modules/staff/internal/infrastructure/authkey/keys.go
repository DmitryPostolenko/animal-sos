package authkey

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Keys struct {
	key          [32]byte
	factorCipher cipher.AEAD
}

func New(key [32]byte) (*Keys, error) {
	s := &Keys{key: key}
	block, err := aes.NewCipher(s.Digest("staff-factor-encryption", nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	s.factorCipher = aead
	return s, nil
}

func (s *Keys) Digest(purpose string, value []byte) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte(purpose))
	mac.Write([]byte{0})
	mac.Write(value)
	return mac.Sum(nil)
}

func (s *Keys) Seal(id value.ID, v []byte) []byte {
	return s.factorCipher.Seal(nil, nil, v, id.Bytes[:])
}

func (s *Keys) Open(id value.ID, v []byte) ([]byte, error) {
	return s.factorCipher.Open(nil, nil, v, id.Bytes[:])
}

func (s *Keys) Random(b []byte) { rand.Read(b) }
func (s *Keys) Token() string {
	var value [32]byte
	rand.Read(value[:])
	return base64.RawURLEncoding.EncodeToString(value[:])
}

// TOTP uses HOTP with a 30-second counter and six digits.
func (s *Keys) TOTP(secret []byte, counter int64) string {
	var input [8]byte
	binary.BigEndian.PutUint64(input[:], uint64(counter))
	mac := hmac.New(sha1.New, secret)
	mac.Write(input[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0xf
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fff_ffff
	return fmt.Sprintf("%06d", value%1_000_000)
}
