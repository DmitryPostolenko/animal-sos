package domain

import (
	"testing"
	"time"
)

func TestProofValidity(t *testing.T) {
	now := time.Unix(100, 0)
	live := Proof{ExpiresAt: now.Add(time.Second), Digest: []byte("a")}
	if !live.Available(now) || live.Available(live.ExpiresAt) || !live.Matches([]byte("a")) || live.Matches([]byte("b")) {
		t.Fatal("invalid time or digest decision")
	}
	for _, p := range []Proof{{Consumed: true}, {Invalidated: true}, {Attempts: MaxAttempts}} {
		p.ExpiresAt = live.ExpiresAt
		if p.Available(now) {
			t.Fatal("inactive proof was accepted")
		}
	}
}
