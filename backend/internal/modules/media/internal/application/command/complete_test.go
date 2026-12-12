package command

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type completions struct {
	records
	snapshot           Snapshot
	duringCopy         func()
	key                string
	copies             int
	recorded, conflict bool
}

func (r *completions) Inspect(context.Context, value.ID, value.ID) (Snapshot, error) {
	return r.snapshot, nil
}

func (r *completions) Conflicts(context.Context, value.ID, []byte, value.ID) (bool, error) {
	return r.conflict, nil
}

func (r *completions) Recorded(context.Context, value.ID, []byte, value.ID) (bool, error) {
	return r.recorded, nil
}

func (r *completions) Record(context.Context, value.ID, []byte, value.ID) error {
	r.recorded = true
	return nil
}

func (r *completions) Stage(_ context.Context, key string, _, _ value.ID) error {
	r.key = key
	return nil
}

func (r *completions) Retain(_ context.Context, key string, ttl time.Duration) error {
	if key != r.key || ttl != 24*time.Hour {
		return errors.New("wrong retention")
	}
	return nil
}

func (r *completions) Attach(_ context.Context, _, _ value.ID, src Source, key string) (State, error) {
	if key != r.key || key == src.Raw {
		return State{}, errors.New("mutable attachment")
	}
	r.calls++
	r.snapshot.State = State{ID: id(4)}
	return r.snapshot.State, nil
}

func (r *completions) Read(_ context.Context, key string, _ int64) ([]byte, error) {
	if r.tx || key != r.snapshot.Raw {
		return nil, errors.New("invalid quarantine read")
	}
	return []byte{1}, nil
}

func (r *completions) PutImmutable(_ context.Context, key, _ string, _ []byte) error {
	if r.tx || r.key != key || !strings.HasPrefix(key, "accepted/") {
		return errors.New("invalid copy")
	}
	r.copies++
	r.duringCopy()
	return nil
}

func TestComplete(t *testing.T) {
	r := &completions{snapshot: Snapshot{Source: Source{Raw: "quarantine/demo", Case: id(2), Size: 1}, Live: true, Active: true}}
	r.owner = id(1)
	s := Complete{Enabled: true, Objects: r, NewID: func() value.ID { return id(8) },
		Work: func(ctx context.Context, fn func(context.Context, Completions) error) error {
			r.tx = true
			defer func() { r.tx = false }()
			return fn(ctx, r)
		}}
	run := func() (State, error) { return s.Execute(t.Context(), identity.Credentials{}, id(3), "key") }
	r.duringCopy = func() { r.snapshot.Active = false }
	if _, err := run(); !errors.Is(err, application.ErrMissing) || r.calls != 0 || r.recorded {
		t.Fatal("attached after case closure")
	}
	r.snapshot.Active = true
	r.duringCopy = func() { r.snapshot.Raw = "quarantine/other" }
	if _, err := run(); !errors.Is(err, application.ErrMissing) || r.calls != 0 {
		t.Fatal("source changed during copy")
	}
	r.duringCopy = func() {}
	if state, err := run(); err != nil || state.ID != id(4) || r.calls != 1 || !r.recorded {
		t.Fatalf("attachment %v", err)
	}
	copies := r.copies
	if state, err := run(); err != nil || state.ID != id(4) || r.calls != 1 || r.copies != copies {
		t.Fatal("copied again on replay")
	}
	r.conflict = true
	if _, err := run(); !errors.Is(err, application.ErrReused) {
		t.Fatal("key conflict ignored")
	}
	r.snapshot.State.ModerationState = "blocked"
	if state, err := run(); !errors.Is(err, application.ErrMissing) || state.ID.Valid {
		t.Fatal("blocked media disclosed on replay")
	}
}
