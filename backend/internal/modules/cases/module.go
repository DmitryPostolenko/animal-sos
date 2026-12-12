package cases

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/cryptoimpl"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/postgres"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/transport/http"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	ReportsEnabled                                bool
	TermsVersion, PrivacyVersion, UGCRulesVersion string
	CreateKey                                     [32]byte
}

type Dependencies struct {
	Account  func(pgx.Tx) identity.ActiveAccount
	Coverage func(pgx.Tx) geo.Coverage
}

type Module struct {
	read          transport.Reader
	edit          transport.Editor
	coordination  transport.Coordination
	participation transport.Participation
}

func New(pool *pgxpool.Pool, dependencies Dependencies, cfg Config) (*Module, error) {
	deps := postgres.Dependencies(dependencies)
	digest := cryptoimpl.Digests(cfg.CreateKey)
	cursor, err := cryptoimpl.NewCursor(digest("case-cursor-key-v1", nil))
	if err != nil {
		return nil, err
	}
	policy := command.Policy{
		ReportsEnabled: cfg.ReportsEnabled,
		TermsVersion:   cfg.TermsVersion, PrivacyVersion: cfg.PrivacyVersion,
		UGCRulesVersion: cfg.UGCRulesVersion,
	}
	search := query.Search{Reader: postgres.NewSearch(pool), Snapshot: postgres.Snapshot(pool), Cursor: cursor}
	reads := query.Cases{
		Work:   postgres.Work(pool, deps, false, func(s postgres.Store) query.Reader { return s }),
		Cursor: cursor,
	}
	publish := command.Publish{
		Work:   postgres.Work(pool, deps, true, func(s postgres.Store) command.PublicationStore { return s }),
		Digest: digest, Policy: policy,
	}
	edit := command.Edit{
		Work:   postgres.Work(pool, deps, true, func(s postgres.Store) command.EditStore { return s }),
		Digest: digest, ReportsEnabled: cfg.ReportsEnabled,
	}
	assignment := command.ChangeAssignment{
		Work:   postgres.Work(pool, deps, true, func(s postgres.Store) command.AssignmentStore { return s }),
		Digest: digest, ReportsEnabled: cfg.ReportsEnabled,
	}
	life := command.Lifecycle{
		Work:   postgres.Work(pool, deps, true, func(s postgres.Store) command.LifecycleStore { return s }),
		Digest: digest, ReportsEnabled: cfg.ReportsEnabled,
	}
	follow := command.FollowUp{
		Work:   postgres.Work(pool, deps, true, func(s postgres.Store) command.FollowStore { return s }),
		Digest: digest, ReportsEnabled: cfg.ReportsEnabled,
	}
	block := command.Block{
		Work:   postgres.Work(pool, deps, true, func(s postgres.Store) command.BlockStore { return s }),
		Digest: digest,
	}
	return &Module{
		read:          transport.Reader{Cases: reads, Search: search.List},
		edit:          transport.Editor{Publish: publish.Execute, Edit: edit.Execute},
		coordination:  transport.Coordination{Assignment: assignment.Execute, Lifecycle: life.Execute},
		participation: transport.Participation{Follow: follow.Execute, Block: block.Execute},
	}, nil
}

// Bind participates in the caller's audit transaction. It never begins or commits one.
func Bind(tx pgx.Tx) contract.StaffOperations { return command.Staff{Store: postgres.Bind(tx)} }
func Revocations(tx pgx.Tx) contract.Revoker  { return Bind(tx) }
func Rules() contract.Rules                   { return command.Rules{} }

func LockForMessage(tx pgx.Tx) contract.LockForMessage {
	return func(ctx context.Context, id value.ID) error {
		_, err := postgres.Bind(tx).LockCase(ctx, id, false)
		return err
	}
}

func Retention(pool *pgxpool.Pool) func(context.Context) error { return postgres.Retention(pool) }
