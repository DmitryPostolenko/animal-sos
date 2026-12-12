package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type EmailChallenge struct {
	ID          string    `json:"challenge_id"`
	ExpiresAt   time.Time `json:"expires_at"`
	ResendAfter time.Time `json:"resend_after"`
}

type Session struct{ Account, Family, Device value.ID }

// Access is bound to the caller's transaction. Each method rechecks the credential.
type Access interface {
	Account(context.Context, Credentials) (value.ID, error)
	Session(context.Context, Credentials) (Session, error)
	Installation(context.Context, Credentials) (Session, error)
}

type StartStaff func(context.Context, string, string, string) (EmailChallenge, error)

type StaffProofs interface {
	Verify(context.Context, value.ID, string, string) (string, error)
	ReserveFactor(context.Context, value.ID, value.ID) error
}

type Erasure struct {
	Credentials Credentials
	Mobile      bool
	Device      value.ID
	IP          string
}

type StartDeletion func(context.Context, Erasure, string, string) (EmailChallenge, error)
type VerifyDeletion func(context.Context, Erasure, value.ID, string) (value.ID, error)
