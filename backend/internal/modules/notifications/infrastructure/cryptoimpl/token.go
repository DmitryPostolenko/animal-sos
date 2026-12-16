package cryptoimpl

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// DeviceTokenCodec protects the token at rest and supplies a stable keyed
// fingerprint for uniqueness checks. Only the delivery worker opens it.
type DeviceTokenCodec struct {
	cipher         cipher.AEAD
	fingerprintKey []byte
}

func NewDeviceTokenCodec(key [32]byte) (*DeviceTokenCodec, error) {
	if key == ([32]byte{}) {
		return nil, errors.New("device token key is required")
	}
	block, err := aes.NewCipher(deriveDeviceKey(key, "device-token-encryption-v1"))
	if err != nil {
		return nil, err
	}
	codec, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &DeviceTokenCodec{cipher: codec, fingerprintKey: deriveDeviceKey(key, "device-token-fingerprint-v1")}, nil
}

func (c *DeviceTokenCodec) Seal(account, device value.ID, token string) ([]byte, []byte) {
	mac := hmac.New(sha256.New, c.fingerprintKey)
	mac.Write([]byte(token))
	return c.cipher.Seal(nil, nil, []byte(token), tokenBinding(account, device)), mac.Sum(nil)
}

func (c *DeviceTokenCodec) Open(account, device value.ID, encrypted []byte) (string, error) {
	plain, err := c.cipher.Open(nil, nil, encrypted, tokenBinding(account, device))
	return string(plain), err
}

func deriveDeviceKey(key [32]byte, purpose string) []byte {
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte(purpose))
	return mac.Sum(nil)
}

func tokenBinding(account, device value.ID) []byte {
	return append(account.Bytes[:], device.Bytes[:]...)
}
