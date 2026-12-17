package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/infrastructure/postgres"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config = cases.Config

type ProfileLock = postgres.ProfileLock

type Dependencies struct {
	Account     func(pgx.Tx) identity.ActiveAccount
	Coverage    func(pgx.Tx) geo.Coverage
	ProfileLock ProfileLock
}

func New(pool *pgxpool.Pool, dependencies Dependencies, cfg Config) (*cases.Module, error) {
	if dependencies.ProfileLock == nil {
		return nil, errors.New("missing responder profile lock")
	}
	deps := postgres.Dependencies{Account: dependencies.Account, Coverage: dependencies.Coverage}
	return cases.New(cases.Work{
		Search:      postgres.NewSearch(pool),
		Snapshot:    postgres.Snapshot(pool),
		Reads:       postgres.Work(pool, deps, false, func(s postgres.Store) query.Reader { return s }),
		Publication: postgres.Work(pool, deps, true, func(s postgres.Store) command.PublicationStore { return s }),
		Edit:        postgres.Work(pool, deps, true, func(s postgres.Store) command.EditStore { return s }),
		Assignment:  postgres.AssignmentWork(pool, deps, dependencies.ProfileLock),
		Lifecycle:   postgres.Work(pool, deps, true, func(s postgres.Store) command.LifecycleStore { return s }),
		Follow:      postgres.Work(pool, deps, true, func(s postgres.Store) command.FollowStore { return s }),
		Block:       postgres.Work(pool, deps, true, func(s postgres.Store) command.BlockStore { return s }),
	}, cfg)
}

// Bind participates in the caller's audit transaction. It never begins or commits one.
func Bind(tx pgx.Tx) contract.StaffOperations { return command.Staff{Store: postgres.Bind(tx)} }
func Revocations(tx pgx.Tx) contract.Revoker  { return Bind(tx) }
func Rules() contract.Rules                   { return cases.Rules() }

func LockForMessage(tx pgx.Tx) contract.LockForMessage {
	return func(ctx context.Context, id value.ID) error {
		_, err := postgres.Bind(tx).LockCase(ctx, id, false)
		return err
	}
}

func Retention(pool *pgxpool.Pool) func(context.Context) error { return postgres.Retention(pool) }
