package postgres

import (
	"context"
	"errors"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	erasure "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Bindings struct {
	Geo          func(pgx.Tx) geo.Directory
	Cases        func(pgx.Tx) cases.CaseAccess
	Review       func(pgx.Tx) moderation.Review
	Applicants   func(pgx.Tx) verification.Applicants
	Jobs         func(pgx.Tx) notices.Jobs
	Requests     func(pgx.Tx) erasure.Requests
	Verification func(pgx.Tx) verification.Verification
	Lifecycle    func(pgx.Tx) cases.StaffOperations
	Coverage     func(pgx.Tx) geo.Coverage
	Proofs       func(pgx.Tx) identity.StaffProofs
	Messages     func(pgx.Tx) messaging.StaffHistory
	Erase        func(pgx.Tx) erasure.Erasure
}

type Store struct {
	tx   pgx.Tx
	bind Bindings
}

func (s Store) Geo() geo.Directory                      { return s.bind.Geo(s.tx) }
func (s Store) Cases() cases.CaseAccess                 { return s.bind.Cases(s.tx) }
func (s Store) Accounts() moderation.Accounts           { return s.bind.Review(s.tx) }
func (s Store) Content() moderation.Content             { return s.bind.Review(s.tx) }
func (s Store) Reports() moderation.Reports             { return s.bind.Review(s.tx) }
func (s Store) Applicants() verification.Applicants     { return s.bind.Applicants(s.tx) }
func (s Store) Jobs() notices.Jobs                      { return s.bind.Jobs(s.tx) }
func (s Store) Requests() erasure.Requests              { return s.bind.Requests(s.tx) }
func (s Store) Verification() verification.Verification { return s.bind.Verification(s.tx) }
func (s Store) Lifecycle() cases.StaffOperations        { return s.bind.Lifecycle(s.tx) }
func (s Store) Coverage() geo.Coverage                  { return s.bind.Coverage(s.tx) }
func (s Store) Proofs() identity.StaffProofs            { return s.bind.Proofs(s.tx) }
func (s Store) Messages() messaging.StaffHistory        { return s.bind.Messages(s.tx) }
func (s Store) Erase() erasure.Erasure                  { return s.bind.Erase(s.tx) }

func (s Store) LimitWait(ctx context.Context) error {
	_, err := dbtx.SetLockTimeout(ctx, s.tx)
	return err
}

type Unit struct {
	Pool *pgxpool.Pool
	Bind Bindings
}

func Within[P any](u Unit, selectPort func(Store) P) application.Work[P] {
	return func(ctx context.Context, apply func(context.Context, P) error) error {
		err := unitofwork.Run(ctx, u.Pool, func(ctx context.Context, tx pgx.Tx) error {
			result := apply(ctx, selectPort(Store{tx: tx, bind: u.Bind}))
			// Keep consumed attempts and audited denials. Any wrapped or technical error aborts.
			switch denial := result.(type) {
			case *application.Failure:
				return unitofwork.CommitDenial(denial)
			case *identity.Failure:
				if denial != identity.ErrUnavailable {
					return unitofwork.CommitDenial(denial)
				}
			}
			return result
		})
		var dbErr *pgconn.PgError
		if errors.As(err, &dbErr) && dbErr.Code == "55P03" {
			return application.ErrBusy
		}
		return err
	}
}
