package domain

import (
	"testing"
	"time"
)

func TestRefreshDecision(t *testing.T) {
	now := time.Unix(100, 0)
	r := Refresh{ExpiresAt: now.Add(time.Second), AttemptDigest: []byte("first")}
	if r.Decide(now, nil) != Rotate {
		t.Fatal("new credential must rotate")
	}
	r.Consumed = true
	if r.Decide(now, []byte("first")) != Replay || r.Decide(now, []byte("second")) != Revoke {
		t.Error("replay must be bound to the original attempt")
	}
	if r.Decide(r.ExpiresAt, []byte("first")) != Reject {
		t.Error("expired replay accepted")
	}
	r.Revoked = true
	if r.Decide(now, []byte("first")) != Reject {
		t.Error("revoked replay accepted")
	}
}
