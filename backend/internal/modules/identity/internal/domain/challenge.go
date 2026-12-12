package domain

import (
	"crypto/hmac"
	"time"
)

const MaxAttempts = 5

type Proof struct {
	ExpiresAt             time.Time
	Attempts              int16
	Consumed, Invalidated bool
	Digest                []byte
}

func (p Proof) Available(at time.Time) bool {
	return !p.Consumed && !p.Invalidated && p.Attempts < MaxAttempts && at.Before(p.ExpiresAt)
}

func (p Proof) Matches(digest []byte) bool { return hmac.Equal(p.Digest, digest) }
