package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion/internal/domain"
)

// CleanupStore uses the savepoint of one leased job.
type CleanupStore interface {
	Erase(context.Context) (bool, error)
	Continue(context.Context) error
	ExpediteObjects(context.Context) error
	PendingObjects(context.Context) (bool, error)
	AwaitObjects(context.Context) error
	Complete(context.Context) error
}

func Advance(ctx context.Context, store CleanupStore, erased bool) error {
	progress := domain.Progress{DataErased: erased, ObjectsScheduled: erased}
	if progress.Next() == domain.EraseData {
		done, err := store.Erase(ctx)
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
