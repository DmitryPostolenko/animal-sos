package unitofwork

import (
	"context"
	"errors"
	"testing"
)

type fake struct {
	beginErr, commitErr        error
	starts, commits, rollbacks int
	badCleanup                 bool
}

func (f *fake) Begin(context.Context) (*fake, error) { f.starts++; return f, f.beginErr }
func (f *fake) Commit(context.Context) error         { f.commits++; return f.commitErr }
func (f *fake) Rollback(ctx context.Context) error {
	_, ok := ctx.Deadline()
	f.badCleanup = ctx.Err() != nil || !ok
	f.rollbacks++
	return nil
}

func TestOutcome(t *testing.T) {
	failure := errors.New("storage")
	denial := errors.New("rejected")
	for _, tc := range []struct {
		name                      string
		begin, work, commit, want error
		commits, rollbacks        int
	}{
		{"success", nil, nil, nil, nil, 1, 0},
		{"begin", failure, nil, nil, failure, 0, 0},
		{"failure", nil, failure, nil, failure, 0, 1},
		{"commit", nil, nil, failure, failure, 1, 1},
		{"denial", nil, CommitDenial(denial), nil, denial, 1, 0},
		{"commit overrides denial", nil, CommitDenial(denial), failure, failure, 1, 1},
		{"joined error", nil, errors.Join(CommitDenial(denial), failure), nil, failure, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fake{beginErr: tc.begin, commitErr: tc.commit}
			called := false
			err := Run(t.Context(), f, func(_ context.Context, tx *fake) error {
				called = true
				if tx != f {
					t.Fatal("wrong tx")
				}
				return tc.work
			})
			if !errors.Is(err, tc.want) || called != (tc.begin == nil) || f.starts != 1 || f.commits != tc.commits || f.rollbacks != tc.rollbacks || f.badCleanup {
				t.Fatalf("outcome %v, tx %+v", err, f)
			}
		})
	}
}

func TestNested(t *testing.T) {
	rejection := errors.New("rejection")
	for _, tc := range []struct {
		name    string
		inner   error
		swallow bool
		want    error
		commits int
	}{
		{"join", nil, false, nil, 1},
		{"denial", CommitDenial(rejection), false, rejection, 1},
		{"failure", rejection, false, rejection, 0},
		{"hidden failure", rejection, true, errAborted, 0},
		{"hidden denial", CommitDenial(rejection), true, errAborted, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := new(fake)
			var leaked context.Context
			err := Run(t.Context(), f, func(ctx context.Context, tx *fake) error {
				leaked = ctx
				err := Run(ctx, f, func(_ context.Context, inner *fake) error {
					if inner != tx {
						t.Fatal("different transaction")
					}
					return tc.inner
				})
				if f.commits+f.rollbacks != 0 {
					t.Fatal("participant finished transaction")
				}
				if tc.swallow {
					return nil
				}
				return err
			})
			if err != tc.want || f.starts != 1 || f.commits != tc.commits || f.rollbacks != 1-tc.commits {
				t.Fatalf("outcome %v, tx %+v", err, f)
			}
			if Run(leaked, f, func(context.Context, *fake) error { return nil }) != errAborted {
				t.Fatal("escaped transaction reused")
			}
		})
	}
}

func TestCancellationAndPanic(t *testing.T) {
	f := new(fake)
	ctx, cancel := context.WithCancel(t.Context())
	err := Run(ctx, f, func(context.Context, *fake) error { cancel(); return nil })
	if !errors.Is(err, context.Canceled) || f.rollbacks != 1 || f.badCleanup {
		t.Fatal("cancellation", err, f)
	}
	if err = Run(ctx, f, nil); !errors.Is(err, context.Canceled) || f.starts != 1 {
		t.Fatal("started after cancellation")
	}
	fail := func(context.Context, *fake) error { panic("interrupted") }
	func() {
		defer func() {
			if recover() != "interrupted" {
				t.Fatal("lost panic")
			}
		}()
		_ = Run(t.Context(), f, fail)
	}()
	err = Run(t.Context(), f, func(ctx context.Context, _ *fake) error {
		defer func() { _ = recover() }()
		return Run(ctx, f, fail)
	})
	if err != errAborted || f.commits != 0 || f.rollbacks != 3 || f.badCleanup {
		t.Fatal("panic cleanup", err, f)
	}
}

func TestCanceledNestedDenialCannotCommit(t *testing.T) {
	f := new(fake)
	err := Run(t.Context(), f, func(ctx context.Context, _ *fake) error {
		child, cancel := context.WithCancel(ctx)
		defer cancel()
		return Run(child, f, func(context.Context, *fake) error {
			cancel()
			return CommitDenial(errors.New("denied"))
		})
	})
	if err != context.Canceled || f.commits != 0 || f.rollbacks != 1 {
		t.Fatal("canceled participant committed", err, f)
	}
}
