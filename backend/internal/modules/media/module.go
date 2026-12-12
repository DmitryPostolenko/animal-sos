package media

import (
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/infrastructure/postgres"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/transport/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct{ handler transport.Handler }

func New(pool *pgxpool.Pool, auth func(pgx.Tx) identity.Access, objects contract.ObjectStore, key [32]byte, enabled bool) *Module {
	limits := application.Limits{Key: key}
	return &Module{handler: transport.Handler{
		Reserve: command.Reserve{
			Work:    postgres.Work(pool, auth, func(r postgres.Store) command.Uploads { return r }),
			Enabled: enabled, Limits: limits, NewID: newID, Sign: objects.SignUpload,
		},
		Complete: command.Complete{
			Work:    postgres.Work(pool, auth, func(r postgres.Store) command.Completions { return r }),
			Enabled: enabled, Limits: limits, NewID: newID, Objects: objects,
		},
		Open: command.Open{
			Work:   postgres.Work(pool, auth, func(r postgres.Store) command.Grants { return r }),
			Limits: limits, Now: time.Now, Sign: objects.SignRead,
		},
		Stream: query.Stream{Work: postgres.Work(pool, auth, func(r postgres.Store) query.Grants { return r }), Objects: objects},
		Remove: command.Remove{Work: postgres.Work(pool, auth, func(r postgres.Store) command.Deletions { return r }), Enabled: enabled},
	}}
}
