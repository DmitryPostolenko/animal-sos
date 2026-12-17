package media

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/transport/worker"
)

// WorkerWork leaves processing, object cleanup and expiry independently replaceable.
type WorkerWork struct {
	Process   func(context.Context, func(context.Context, job.Queue) error) error
	Cleanup   job.CleanupQueue
	Retention job.Retention
}

func NewWorker(work WorkerWork, store contract.ObjectStore, processor application.Processor) worker.Runner {
	return worker.Runner{
		Process:   job.Process{Work: work.Process, Objects: store, Processor: processor, NewID: newID},
		Cleanup:   job.Cleanup{Queue: work.Cleanup, Delete: store.Delete, NewID: newID},
		Retention: work.Retention,
	}
}
