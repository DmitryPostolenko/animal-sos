package application

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Work binds the exact ports a use case needs for the lifetime of a transaction.
type Work[S any] func(context.Context, func(context.Context, S) error) error

// Execute never exposes a token, profile or receipt from an unsuccessful commit.
func Execute[S, R any](ctx context.Context, work Work[S], run func(context.Context, S) (R, error)) (R, error) {
	var result R
	err := work(ctx, func(ctx context.Context, s S) error {
		var err error
		result, err = run(ctx, s)
		return err
	})
	if err != nil {
		var zero R
		return zero, err
	}
	return result, nil
}

type Clock func() time.Time
type Digest func(string, ...[]byte) []byte

func TokenDigest(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

type Account struct {
	ID     value.ID
	Status string
}

type Accounts interface {
	LockAccount(context.Context, value.ID) (Account, error)
}

type Versions struct{ Terms, Privacy string }

func (v Versions) Check(current Versions) error {
	if v != current {
		return contract.ErrDocuments
	}
	return nil
}

type Profile struct {
	ID                  string   `json:"id"`
	DisplayName         *string  `json:"display_name"`
	Locale              string   `json:"locale"`
	Status              string   `json:"status"`
	Roles               []string `json:"roles"`
	UsageIntent         *string  `json:"usage_intent"`
	HasResponderProfile bool     `json:"has_responder_profile"`
}

type ProfilePatch struct{ DisplayName, Locale *string }

// CommitDenial preserves consumed proof attempts and family revocations.
// Wrapping an error or returning a storage failure always requests rollback.
func CommitDenial(err error) bool {
	denial, ok := err.(*contract.Failure)
	return ok && (denial == contract.ErrChallenge || denial == contract.ErrDocuments || denial == contract.ErrRefresh)
}
