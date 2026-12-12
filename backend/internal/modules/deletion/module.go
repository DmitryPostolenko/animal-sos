package deletion

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/infrastructure/journal"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/infrastructure/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Journal = journal.Journal

func OpenJournal(path string, key [32]byte) (*Journal, error) { return journal.OpenJournal(path, key) }

type Service struct {
	application.Maintenance
	application.Worker
	bind func(pgx.Tx) postgres.Store
	pool *pgxpool.Pool
}

type Proofs struct {
	Start identity.StartDeletion
	Bind  func(pgx.Tx) identity.VerifyDeletion
}

func New(pool *pgxpool.Pool, archive *Journal, revoker func(pgx.Tx) cases.Revoker) *Service {
	bind := func(tx pgx.Tx) postgres.Store { return postgres.Bind(tx, revoker(tx)) }
	maintenance := application.Maintenance{
		Journal: archive,
		Mirror: func(ctx context.Context, f func(context.Context, application.MirrorStore) error) error {
			return unitofwork.Run(ctx, pool, func(ctx context.Context, tx pgx.Tx) error { return f(ctx, bind(tx)) })
		},
		Recover: func(ctx context.Context, f func(context.Context, application.ReplayStore) error) error {
			return pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error { return f(ctx, bind(tx)) })
		},
	}
	return &Service{Maintenance: maintenance, Worker: application.Worker{Queue: postgres.Queue{Pool: pool}}, pool: pool, bind: bind}
}

func (s *Service) Bind(tx pgx.Tx) contract.Erasure {
	return application.Intake{Store: s.bind(tx), Journal: s.Journal}
}

func (s *Service) confirmation(auth Proofs) application.Confirmation {
	return application.Confirmation{Work: func(ctx context.Context, apply func(context.Context, identity.VerifyDeletion, contract.Erasure) error) error {
		return unitofwork.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
			err := apply(ctx, auth.Bind(tx), s.Bind(tx))
			if denial, ok := err.(*identity.Failure); ok && denial != identity.ErrUnavailable {
				return unitofwork.CommitDenial(denial)
			}
			return err
		})
	}}
}
