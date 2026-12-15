package media

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
)

// Erasure binds case media retirement without requiring object storage.
func Erasure(tx pgx.Tx) contract.Erasure { return postgres.BindErasure(tx) }
