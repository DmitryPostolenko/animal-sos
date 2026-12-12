package application

import (
	"context"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type SessionsStore interface {
	AccessStore
	AdvanceChallenge(ctx context.Context, id value.ID, nextDigest []byte, account value.ID, expires time.Time) (int64, error)
	ChallengeAccount(ctx context.Context, email string) (value.ID, error)
	ClearPending(ctx context.Context, id value.ID) error
	CountFactorAttempt(ctx context.Context, id value.ID) error
	CreateSession(ctx context.Context, accountID value.ID, tokenDigest []byte, expiresAt time.Time) (value.ID, error)
	HasActiveFactor(ctx context.Context, account value.ID) (bool, error)
	HasFactor(ctx context.Context, accountID value.ID) (bool, error)
	InsertFactor(ctx context.Context, accountID value.ID, secret []byte, lastCounter int64, recovery [][]byte) error
	LockChallenge(ctx context.Context, tokenDigest []byte, challengeID value.ID) (value.ID, error)
	LockFactor(ctx context.Context, account value.ID) (LockFactorResult, error)
	LockPending(ctx context.Context, digest []byte, accountID value.ID) (LockPendingResult, error)
	PendingAccount(ctx context.Context, digest []byte) (value.ID, error)
	Proofs() identity.StaffProofs
	RecordFactorProof(ctx context.Context, account value.ID, lastCounter int64, recovery [][]byte) error
	RefreshStepUp(ctx context.Context, id value.ID, expires time.Time) error
	RevokeSession(ctx context.Context, id value.ID) error
	StageFactor(ctx context.Context, id value.ID, encrypted []byte, digests [][]byte) error
	StartChallenge(ctx context.Context, tokenDigest []byte, challengeID value.ID, expiresAt time.Time) error
}

type Sessions struct {
	Access
	Work  Work[SessionsStore]
	Keys  FactorKeys
	Now   func() time.Time
	Start identity.StartStaff
}
