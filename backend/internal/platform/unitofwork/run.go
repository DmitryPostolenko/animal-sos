// Package unitofwork coordinates a single transaction across synchronous calls.
package unitofwork

import (
	"context"
	"errors"
	"time"
)

type Transaction interface {
	Commit(context.Context) error
	Rollback(context.Context) error
}

type source[T Transaction] interface {
	comparable
	Begin(context.Context) (T, error)
}

type key[S comparable] struct{ source S }
type scope[T Transaction] struct {
	tx     T
	closed bool
	failed bool
	denied *denial
}

type denial struct{ error }

// CommitDenial explicitly retains writes such as a consumed verification attempt.
// Return the marker directly. Wrapping or joining it with another error aborts.
func CommitDenial(reason error) error {
	if reason == nil {
		return errors.New("missing denial reason")
	}
	return &denial{reason}
}

var errAborted = errors.New("transaction aborted by nested work")

// Run owns commit and rollback. Within the callback, pass the supplied context
// to collaborating adapters using the same pool. Like the transaction itself,
// this context is scoped to synchronous work and must not be shared by goroutines.
func Run[T Transaction, S source[T]](ctx context.Context, db S, work func(context.Context, T) error) error {
	k := key[S]{db}
	if active, ok := ctx.Value(k).(*scope[T]); ok {
		return active.join(ctx, work)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	active := &scope[T]{tx: tx}
	committed := false
	defer func() {
		active.closed = true
		if committed {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	result := work(context.WithValue(ctx, k, active), tx)
	denied, _ := result.(*denial)
	if result != nil && denied == nil {
		return result
	}
	if active.failed || (active.denied != nil && denied != active.denied) {
		return errAborted
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	if denied != nil {
		return denied.error
	}
	return nil
}

func (s *scope[T]) join(ctx context.Context, work func(context.Context, T) error) error {
	if s.closed || s.failed || s.denied != nil {
		return errAborted
	}
	// Default to rollback if a nested panic is recovered by its caller.
	returned := false
	defer func() {
		if !returned {
			s.failed = true
		}
	}()
	if err := ctx.Err(); err != nil {
		return err
	}
	err := work(ctx, s.tx)
	returned = true
	if canceled := ctx.Err(); canceled != nil {
		s.failed = true
		return canceled
	}
	if d, ok := err.(*denial); ok && (s.denied == nil || d == s.denied) {
		s.denied = d
	} else if err != nil {
		s.failed = true
	}
	return err
}
