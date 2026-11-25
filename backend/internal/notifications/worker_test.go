package notifications

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestRetryDelayMillis(t *testing.T) {
	first := pgtype.UUID{Valid: true}
	second := first
	binary.BigEndian.PutUint32(second.Bytes[:4], 257)
	for _, tc := range []struct {
		attempt, minDelay, maxDelay int32
	}{
		{math.MinInt32, 500, 1000},
		{1, 500, 1000},
		{2, 1000, 2000},
		{3, 2000, 4000},
		{4, 4000, 8000},
		{maxAttempts, 8000, 16000},
		{math.MaxInt32, 30000, 60000},
	} {
		for _, job := range []pgtype.UUID{first, second} {
			got := retryDelayMillis(job, tc.attempt)
			if got < tc.minDelay || got > tc.maxDelay || got != retryDelayMillis(job, tc.attempt) {
				t.Fatalf("attempt %d: unstable or out-of-window delay %d", tc.attempt, got)
			}
		}
		if retryDelayMillis(first, tc.attempt) == retryDelayMillis(second, tc.attempt) {
			t.Fatalf("attempt %d: expected different retry times", tc.attempt)
		}
	}
}
