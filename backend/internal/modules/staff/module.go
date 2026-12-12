package staff

import (
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/infrastructure/authkey"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/infrastructure/postgres"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/transport/http"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Bindings = postgres.Bindings

type Dependencies struct {
	Bindings Bindings
	Start    identity.StartStaff
	Media    media.Reader
	Rules    cases.Rules
}

func New(db *pgxpool.Pool, origin string, key [32]byte, deps Dependencies) (*transport.Routes, error) {
	keys, err := authkey.New(key)
	if err != nil {
		return nil, err
	}
	u := postgres.Unit{Pool: db, Bind: deps.Bindings}
	access := application.Access{Digest: keys.Digest}
	return &transport.Routes{
		Origin: origin, Access: access, Rules: deps.Rules,
		Sessions: application.Sessions{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.SessionsStore { return s }),
			Start:  deps.Start, Keys: keys, Now: time.Now,
		},
		Grants: application.Grants{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.GrantsStore { return s }),
		},
		Directory: application.Directory{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.DirectoryStore { return s }),
		},
		Profiles: application.Profiles{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.ProfilesStore { return s }),
		},
		Casework: application.Casework{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.CaseworkStore { return s }),
		},
		Operations: application.Operations{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.OperationsStore { return s }),
		},
		Reviews: application.Reviews{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.ReviewsStore { return s }),
		},
		Moderation: application.Moderation{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.ModerationStore { return s }),
		},
		Media: application.Media{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.MediaStore { return s }),
			Reader: deps.Media, Token: keys.Token,
		},
		Deletion: application.Deletion{
			Access: access,
			Work:   postgres.Within(u, func(s postgres.Store) application.DeletionStore { return s }),
		},
	}, nil
}
