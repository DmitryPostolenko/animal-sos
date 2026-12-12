package domain

import (
	"crypto/hmac"
	"time"
)

type RefreshAction int

const (
	Reject RefreshAction = iota
	Rotate
	Replay
	Revoke
)

type Refresh struct {
	Revoked, Consumed bool
	ExpiresAt         time.Time
	AttemptDigest     []byte
}

// A different attempt on an already consumed credential revokes the family.
func (p Refresh) Decide(at time.Time, attempt []byte) RefreshAction {
	switch {
	case p.Revoked || !at.Before(p.ExpiresAt):
		return Reject
	case !p.Consumed:
		return Rotate
	case hmac.Equal(p.AttemptDigest, attempt):
		return Replay
	default:
		return Revoke
	}
}
