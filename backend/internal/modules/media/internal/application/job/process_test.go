package job

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type queue struct {
	task                            Task
	locks                           Locks
	tx, expired, exhausted, aborted bool
	processorErr                    error
	retained, copies, leases        int
	state                           string
}

func (r *queue) work(ctx context.Context, fn func(context.Context, Queue) error) error {
	r.tx = true
	defer func() { r.tx = false }()
	prior := r.retained
	err := fn(ctx, r)
	if err != nil {
		r.retained = prior
		r.aborted = true
	}
	return err
}

func (r *queue) Claim(context.Context) (*Task, error)                    { copy := r.task; return &copy, nil }
func (r *queue) Stage(context.Context, string, value.ID, value.ID) error { return nil }
func (r *queue) Exhaust(context.Context, value.ID) error                 { r.exhausted = true; return nil }
func (r *queue) Lease(context.Context, Task) error                       { r.leases++; return nil }
func (r *queue) Lock(context.Context, Task) (Locks, error)               { return r.locks, nil }
func (r *queue) Retain(context.Context, string, time.Duration) error     { r.retained++; return nil }
func (r *queue) Finish(_ context.Context, task Task, state string, processed, preview *string, retry int) (bool, error) {
	if retry != task.Attempts*3 || (state == "ready") != (processed != nil && preview != nil) {
		return false, errors.New("completion policy")
	}
	if r.expired {
		return false, nil
	}
	r.state = state
	return true, nil
}

func (r *queue) Read(context.Context, string, int64) ([]byte, error) {
	if r.tx {
		return nil, errors.New("read under lock")
	}
	return []byte{1}, nil
}

func (r *queue) Process(context.Context, []byte, string) (domain.Derivatives, error) {
	if r.tx {
		return domain.Derivatives{}, errors.New("decode under lock")
	}
	return domain.Derivatives{Processed: []byte{1}, Preview: []byte{2}, ContentType: "image/jpeg"}, r.processorErr
}

func (r *queue) PutImmutable(context.Context, string, string, []byte) error {
	if r.tx {
		return errors.New("write under lock")
	}
	r.copies++
	return nil
}

func TestProcess(t *testing.T) {
	for _, tc := range []struct {
		name, state             string
		attempts                int
		failure                 error
		revoked, expired, stale bool
	}{
		{name: "ready", state: "ready"},
		{name: "transient", state: "queued", failure: errors.New("busy")},
		{name: "invalid", state: "failed", failure: domain.ErrInvalidImage},
		{name: "blocked while deriving", state: "failed", revoked: true},
		{name: "lease lost before final check", stale: true},
		{name: "lease expired while retaining", expired: true},
		{name: "exhausted", attempts: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &queue{expired: tc.expired, processorErr: tc.failure, locks: Locks{OwnerActive: true, CaseActive: true, Current: !tc.stale, Allowed: !tc.revoked}}
			r.task.Photo.Size = 1
			r.task.Attempts = tc.attempts
			p := Process{Work: r.work, Processor: r, Objects: r, NewID: func() value.ID { return value.ID{Valid: true} }}
			worked, err := p.Next(t.Context())
			if !worked || err != nil || r.state != tc.state || r.aborted != tc.expired {
				t.Fatalf("unexpected completion %q aborted=%v err=%v", r.state, r.aborted, err)
			}
			if tc.state == "ready" {
				if r.retained != 2 || r.copies != 2 || r.leases != 1 {
					t.Fatal("both variants required")
				}
			} else if r.retained != 0 {
				t.Fatal("orphaned variant retained")
			}
			if tc.attempts >= 4 && (!r.exhausted || r.leases != 0 || r.copies != 0) {
				t.Fatal("exhausted processing retried")
			}
		})
	}
}
