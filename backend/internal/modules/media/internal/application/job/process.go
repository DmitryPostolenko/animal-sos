package job

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var errLease = errors.New("media lease expired")

type Task struct {
	ID, Case, Owner, Upload, Token value.ID
	Photo                          application.Photo
	Attempts                       int
}

type Locks struct {
	Current, OwnerActive, CaseActive, Allowed bool
}

type Queue interface {
	Claim(context.Context) (*Task, error)
	Exhaust(context.Context, value.ID) error
	Stage(context.Context, string, value.ID, value.ID) error
	Lease(context.Context, Task) error
	Lock(context.Context, Task) (Locks, error)
	Retain(context.Context, string, time.Duration) error
	Finish(context.Context, Task, string, *string, *string, int) (bool, error)
}

type Process struct {
	Work      func(context.Context, func(context.Context, Queue) error) error
	Objects   application.ObjectStore
	Processor application.Processor
	NewID     application.NewID
}

// Next keeps decoding and object I/O outside both the claim and completion.
func (p Process) Next(ctx context.Context) (bool, error) {
	var task *Task
	err := p.Work(ctx, func(ctx context.Context, r Queue) error {
		var err error
		task, err = r.Claim(ctx)
		if err != nil || task == nil {
			return err
		}
		if task.Attempts >= domain.MaxAttempts {
			return r.Exhaust(ctx, task.ID)
		}
		task.Token = p.NewID()
		task.Photo.Processed = "processed/" + task.Token.String()
		task.Photo.Preview = "preview/" + task.Token.String()
		for _, key := range []string{task.Photo.Processed, task.Photo.Preview} {
			if err := r.Stage(ctx, key, task.Owner, task.Case); err != nil {
				return err
			}
		}
		task.Attempts++
		return r.Lease(ctx, *task)
	})
	if err != nil || task == nil || !task.Token.Valid {
		return task != nil, err
	}
	work, cancel := context.WithTimeout(ctx, 45*time.Second)
	err = task.Photo.Derive(work, p.Objects, p.Processor)
	cancel()
	permanent := errors.Is(err, domain.ErrInvalidImage) || errors.Is(err, contract.ErrObjectTooLarge) || errors.Is(err, contract.ErrObjectMissing)
	return true, p.finish(ctx, *task, err == nil, permanent)
}

func (p Process) finish(ctx context.Context, t Task, success, permanent bool) error {
	err := p.Work(ctx, func(ctx context.Context, r Queue) error {
		locks, err := r.Lock(ctx, t)
		if err != nil || !locks.Current {
			return err
		}
		state := domain.Completion{OwnerActive: locks.OwnerActive, CaseActive: locks.CaseActive, Allowed: locks.Allowed,
			Success: success, Permanent: permanent, Attempts: t.Attempts}.State()
		var processed, preview *string
		if state == "ready" {
			if err = r.Retain(ctx, t.Photo.Processed, 0); err != nil {
				return err
			}
			if err = r.Retain(ctx, t.Photo.Preview, 0); err != nil {
				return err
			}
			processed, preview = &t.Photo.Processed, &t.Photo.Preview
		}
		updated, err := r.Finish(ctx, t, state, processed, preview, t.Attempts*3)
		if err != nil {
			return err
		}
		if !updated {
			return errLease
		}
		return nil
	})
	// An expired lease must roll back both retention updates. Its successor
	// owns completion and the old candidate objects remain due for cleanup.
	if errors.Is(err, errLease) {
		return nil
	}
	return err
}
