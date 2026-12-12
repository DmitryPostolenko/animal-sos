package media

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/transport/worker"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewWorker(pool *pgxpool.Pool, store contract.ObjectStore, processor application.Processor) worker.Runner {
	jobs := postgres.Jobs{Pool: pool}
	return worker.Runner{
		Process:   job.Process{Work: jobs.Work, Objects: store, Processor: processor, NewID: newID},
		Cleanup:   job.Cleanup{Queue: jobs, Delete: store.Delete, NewID: newID},
		Retention: jobs,
	}
}
