// Package erasurebatch is restricted to the Cases and Erasure infrastructure
// assembly. It does not expose an arbitrary batch, executor or transaction.
package erasurebatch

import (
	"crypto/sha256"
	"errors"
	"fmt"
)

const senderOutboxDigest = "0c2fbd92b33ccffec387fff7d712bedec356c462b2c4ce81b5aaa48bdf5ee46b"

// SenderOutboxDeletion seals the sender-only outbox contribution.
type SenderOutboxDeletion struct{ sentence string }

// NewSenderOutboxDeletion admits only the pinned sender-only statement.
func NewSenderOutboxDeletion(sentence string) SenderOutboxDeletion {
	if fmt.Sprintf("%x", sha256.Sum256([]byte(sentence))) != senderOutboxDigest {
		return SenderOutboxDeletion{}
	}
	return SenderOutboxDeletion{sentence: sentence}
}

// SenderOutboxSQL supplies the sealed statement to Erasure's SQL runner.
func (d SenderOutboxDeletion) SenderOutboxSQL() (string, error) {
	if d.sentence == "" {
		return "", errors.New("sender outbox batch contribution is unavailable")
	}
	return d.sentence, nil
}
