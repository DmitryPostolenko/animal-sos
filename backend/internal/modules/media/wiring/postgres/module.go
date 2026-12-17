package postgres

import (
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/infrastructure/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// New keeps authorization and each operation in the caller's database work unit.
func New(pool *pgxpool.Pool, auth func(pgx.Tx) identity.Access, objects contract.ObjectStore, key [32]byte, enabled bool) *media.Module {
	return media.New(media.Work{
		Uploads:     postgres.Work(pool, auth, func(r postgres.Store) command.Uploads { return r }),
		Completions: postgres.Work(pool, auth, func(r postgres.Store) command.Completions { return r }),
		Grants:      postgres.Work(pool, auth, func(r postgres.Store) command.Grants { return r }),
		Streams:     postgres.Work(pool, auth, func(r postgres.Store) query.Grants { return r }),
		Deletions:   postgres.Work(pool, auth, func(r postgres.Store) command.Deletions { return r }),
	}, objects, key, enabled)
}
