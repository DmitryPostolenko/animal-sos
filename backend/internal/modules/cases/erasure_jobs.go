package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// ErasureJobs uses the caller's transaction, including during journal replay.
func ErasureJobs(tx pgx.Tx) contract.ErasureJobs { return postgres.BindErasureJobs(tx) }
