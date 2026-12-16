// Package erasurebatch is restricted to the Cases and Erasure infrastructure
// assembly. It does not expose an arbitrary batch, executor or transaction.
package erasurebatch

import (
	"crypto/sha256"
	"errors"
	"fmt"
)

const observationDigest = "71b7bc259e19b16066acd90734434b224fc28e0efb70bd47a1968b3f4dd94f91"

// CaseObservationDeletion seals the only supported Cases contribution.
type CaseObservationDeletion struct{ sentence string }

// NewCaseObservationDeletion admits only the pinned case-only statement.
func NewCaseObservationDeletion(sentence string) CaseObservationDeletion {
	if fmt.Sprintf("%x", sha256.Sum256([]byte(sentence))) != observationDigest {
		return CaseObservationDeletion{}
	}
	return CaseObservationDeletion{sentence: sentence}
}

// CaseObservationSQL supplies the sealed statement to Erasure's SQL runner.
func (d CaseObservationDeletion) CaseObservationSQL() (string, error) {
	if d.sentence == "" {
		return "", errors.New("case observation batch contribution is unavailable")
	}
	return d.sentence, nil
}
