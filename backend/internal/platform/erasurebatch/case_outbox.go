// Package erasurebatch is restricted to the Cases and Erasure infrastructure
// assembly. It does not expose an arbitrary batch, executor or transaction.
package erasurebatch

import (
	"crypto/sha256"
	"errors"
	"fmt"
)

const outboxDigest = "a034a3be635acb795fbd0d174b1ed72b0553b42cc5efdde95683984a045867ec"

// CaseOutboxDeletion seals the case-only outbox contribution.
type CaseOutboxDeletion struct{ sentence string }

// NewCaseOutboxDeletion admits only the pinned case-only statement.
func NewCaseOutboxDeletion(sentence string) CaseOutboxDeletion {
	if fmt.Sprintf("%x", sha256.Sum256([]byte(sentence))) != outboxDigest {
		return CaseOutboxDeletion{}
	}
	return CaseOutboxDeletion{sentence: sentence}
}

// CaseOutboxSQL supplies the sealed statement to Erasure's SQL runner.
func (d CaseOutboxDeletion) CaseOutboxSQL() (string, error) {
	if d.sentence == "" {
		return "", errors.New("case outbox batch contribution is unavailable")
	}
	return d.sentence, nil
}
