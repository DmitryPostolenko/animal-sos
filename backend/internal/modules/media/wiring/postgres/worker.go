package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/infrastructure/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/transport/worker"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewWorker(pool *pgxpool.Pool, store contract.ObjectStore, processor media.Processor) worker.Runner {
	jobs := postgres.Jobs{Pool: pool}
	return media.NewWorker(media.WorkerWork{Process: jobs.Work, Cleanup: jobs, Retention: jobs}, store, processor)
}
