package domain

import (
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestPushRetryBudget(t *testing.T) {
	attempts := int32(1)
	status, code, delay := PushOutcome([16]byte{}, attempts, PushResult{Code: "THROTTLED", RetryAfter: 2 * time.Minute})
	if status != "pending" || code != "THROTTLED" || delay != 2*time.Minute {
		t.Fatal("throttled push ignored Retry-After")
	}
	attempts = MaxAttempts
	status, code, _ = PushOutcome([16]byte{}, attempts, PushResult{Code: "TRANSIENT"})
	if status != "failed" || code != "TRANSIENT" {
		t.Fatal("final failure did not stop retries")
	}
	if _, code, _ := PushOutcome([16]byte{}, attempts, PushResult{Code: "DEMO private external error"}); code != "PROVIDER_REJECTED" {
		t.Fatal("external error text escaped the safe code allowlist")
	}
}

func TestRetryDelayMillis(t *testing.T) {
	first := [16]byte{}
	second := first
	binary.BigEndian.PutUint32(second[:4], 257)
	for _, tc := range []struct {
		attempt, minDelay, maxDelay int32
	}{
		{math.MinInt32, 500, 1000},
		{1, 500, 1000},
		{2, 1000, 2000},
		{3, 2000, 4000},
		{4, 4000, 8000},
		{MaxAttempts, 8000, 16000},
		{math.MaxInt32, 30000, 60000},
	} {
		for _, job := range [][16]byte{first, second} {
			got := RetryDelayMillis(job, tc.attempt)
			if got < tc.minDelay || got > tc.maxDelay || got != RetryDelayMillis(job, tc.attempt) {
				t.Fatalf("attempt %d: unstable or out-of-window delay %d", tc.attempt, got)
			}
		}
		if RetryDelayMillis(first, tc.attempt) == RetryDelayMillis(second, tc.attempt) {
			t.Fatalf("attempt %d: expected different retry times", tc.attempt)
		}
	}
}
