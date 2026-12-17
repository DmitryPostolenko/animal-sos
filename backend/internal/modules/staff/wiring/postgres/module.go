package postgres

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/infrastructure/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Bindings = postgres.Bindings
type Config = staff.Config

func New(db *pgxpool.Pool, bind Bindings, cfg Config) (*staff.Module, error) {
	u := postgres.Unit{Pool: db, Bind: bind}
	return staff.New(staff.Work{
		Sessions:   postgres.Within(u, func(s postgres.Store) application.SessionsStore { return s }),
		Grants:     postgres.Within(u, func(s postgres.Store) application.GrantsStore { return s }),
		Directory:  postgres.Within(u, func(s postgres.Store) application.DirectoryStore { return s }),
		Profiles:   postgres.Within(u, func(s postgres.Store) application.ProfilesStore { return s }),
		Casework:   postgres.Within(u, func(s postgres.Store) application.CaseworkStore { return s }),
		Operations: postgres.Within(u, func(s postgres.Store) application.OperationsStore { return s }),
		Reviews:    postgres.Within(u, func(s postgres.Store) application.ReviewsStore { return s }),
		Moderation: postgres.Within(u, func(s postgres.Store) application.ModerationStore { return s }),
		Media:      postgres.Within(u, func(s postgres.Store) application.MediaStore { return s }),
		Deletion:   postgres.Within(u, func(s postgres.Store) application.DeletionStore { return s }),
	}, cfg)
}
