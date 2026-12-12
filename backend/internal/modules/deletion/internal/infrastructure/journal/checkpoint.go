package journal

import (
	"crypto/hmac"
	"crypto/sha256"
)

func deriveCheckpointKey(key [32]byte) [32]byte {
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte("animal-sos/deletion/journal-checkpoint-key/v1"))
	return [32]byte(mac.Sum(nil))
}

func (j *Journal) Sign(body []byte) []byte {
	mac := hmac.New(sha256.New, j.checkpointKey[:])
	mac.Write(body)
	return mac.Sum(nil)
}
