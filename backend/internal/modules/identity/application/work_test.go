package application

import (
	"fmt"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
)

func TestDenialCommitPolicy(t *testing.T) {
	for _, err := range []error{contract.ErrChallenge, contract.ErrDocuments, contract.ErrRefresh} {
		if !CommitDenial(err) {
			t.Fatal("a proof attempt or revocation would roll back")
		}
	}
	for _, err := range []error{nil, contract.ErrUnavailable, contract.ErrKeyUsed, contract.ErrRequired, fmt.Errorf("failed write: %w", contract.ErrChallenge)} {
		if CommitDenial(err) {
			t.Fatal("unexpected commit")
		}
	}
}
