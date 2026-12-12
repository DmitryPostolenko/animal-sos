package retention

import (
	"context"
	"errors"
	"testing"
)

func TestIndependentCleanup(t *testing.T) {
	first, last := errors.New("first"), errors.New("last")
	count := 0
	task := func(failure error) Task { return func(context.Context) error { count++; return failure } }
	err := Sweep{task(first), task(nil), task(last)}.Once(t.Context())
	if count != 3 || !errors.Is(err, first) || !errors.Is(err, last) {
		t.Fatal("a failed sweep skipped or hid another result")
	}
}
