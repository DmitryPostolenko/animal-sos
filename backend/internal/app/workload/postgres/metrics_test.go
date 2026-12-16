package postgres

import (
	"errors"
	"testing"
)

type countsRow struct{ failure error }

func (r countsRow) Scan(dest ...any) error {
	for i, field := range dest {
		*field.(*int64) = int64(i + 1)
	}
	return r.failure
}

func TestWorkloadCounters(t *testing.T) {
	got, err := scanCounters(countsRow{})
	if err != nil || got != (Counters{OutboxLag: 1, Retrying: 2, Failed: 3, PushAttempts: 4, PushFailed: 5, MediaFailed: 6, RetentionDue: 7, RetentionLag: 8, UnassignedAge: 9}) {
		t.Fatal("aggregate fields out of order", err)
	}
	failure := errors.New("partial scan")
	if got, err = scanCounters(countsRow{failure}); err != failure || got != (Counters{}) {
		t.Fatal("partial counters escaped a failed scan", err)
	}
}
