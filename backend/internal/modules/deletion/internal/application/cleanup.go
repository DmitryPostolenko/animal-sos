package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// CleanupStore uses the savepoint of one leased job.
type CleanupStore interface {
	TargetCase() value.ID
	LockMarkedCase(context.Context, value.ID) (bool, error)
	LockInactiveAccount(context.Context) (bool, error)
	NextAuthoredCase(context.Context) (value.ID, bool, error)
	EraseCase(context.Context, value.ID) error
	EraseAccount(context.Context) error
	Continue(context.Context) error
	ExpediteObjects(context.Context) error
	PendingObjects(context.Context) (bool, error)
	AwaitObjects(context.Context) error
	Complete(context.Context) error
}

func Advance(ctx context.Context, store CleanupStore, erased bool) error {
	progress := domain.Progress{DataErased: erased, ObjectsScheduled: erased}
	if progress.Next() == domain.EraseData {
		done, err := eraseNext(ctx, store)
		if err != nil {
			return err
		}
		progress.DataErased = done
		progress.MoreCases = !done
	}
	switch progress.Next() {
	case domain.ContinueErasure:
		return store.Continue(ctx)
	case domain.QueueObjectCleanup:
		// Preserve the upload and sweep windows for requests already in flight.
		if err := store.ExpediteObjects(ctx); err != nil {
			return err
		}
		progress.ObjectsScheduled = true
	}
	pending, err := store.PendingObjects(ctx)
	if err != nil {
		return err
	}
	progress.ObjectsPending = pending
	if progress.Next() == domain.WaitForObjects {
		return store.AwaitObjects(ctx)
	}
	return store.Complete(ctx)
}

// Commit at most one authored case per attempt. The marker and handoff
// must already have been recorded together by the intake transaction.
func eraseNext(ctx context.Context, store CleanupStore) (bool, error) {
	if id := store.TargetCase(); id.Valid {
		marked, err := store.LockMarkedCase(ctx, id)
		if err != nil {
			return false, err
		}
		if !marked {
			return false, contract.ErrNotDeletable
		}
		return true, store.EraseCase(ctx, id)
	}
	inactive, err := store.LockInactiveAccount(ctx)
	if err != nil {
		return false, err
	}
	if !inactive {
		return false, contract.ErrNotDeletable
	}
	id, marked, err := store.NextAuthoredCase(ctx)
	if err != nil {
		return false, err
	}
	if !id.Valid {
		return true, store.EraseAccount(ctx)
	}
	if !marked {
		return false, contract.ErrNotDeletable
	}
	return false, store.EraseCase(ctx, id)
}
