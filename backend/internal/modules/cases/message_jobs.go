package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// CaseMessageJobs binds only the case-message retirement operation.
func CaseMessageJobs(tx pgx.Tx) contract.MessageJobs { return postgres.BindMessageJobs(tx) }
