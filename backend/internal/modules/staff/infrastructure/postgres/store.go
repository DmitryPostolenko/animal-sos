package postgres

import (
	"context"
	"errors"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	erasure "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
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
	Suspension   func(pgx.Tx) cases.SuspensionCoordination
	Visibility   func(pgx.Tx) cases.CaseVisibility
	Proofs       func(pgx.Tx) identity.StaffProofs
	Messages     func(pgx.Tx) messaging.StaffHistory
	Erase        func(pgx.Tx) erasure.Erasure

	MediaGrantTarget   func(pgx.Tx) media.StaffGrantTargetReader
	MediaModeration    func(pgx.Tx) media.ModerationTarget
	ReportMessage      func(pgx.Tx) messaging.StaffReportMessage
	MessageModeration  func(pgx.Tx) messaging.ModerationTarget
	MessageJobs        func(pgx.Tx) cases.MessageJobs
	MessageInbox       func(pgx.Tx) notices.MessageInbox
	Outreach           func(pgx.Tx) notices.CaseOutreach
	AccountStatus      func(pgx.Tx) identity.AccountModerationTarget
	TaskResolver       func(pgx.Tx) cases.OperatorTaskResolver
	CaseOutbox         func(pgx.Tx) cases.OutboxRequeuer
	RegionCoordination func(pgx.Tx) cases.RegionCoordination
}

type Store struct {
	tx   pgx.Tx
	bind Bindings
}

func (s Store) Geo() geo.Directory                       { return s.bind.Geo(s.tx) }
func (s Store) Cases() cases.CaseAccess                  { return s.bind.Cases(s.tx) }
func (s Store) Accounts() moderation.Accounts            { return s.bind.Review(s.tx) }
func (s Store) Content() moderation.Content              { return s.bind.Review(s.tx) }
func (s Store) MediaModeration() media.ModerationTarget  { return s.bind.MediaModeration(s.tx) }
func (s Store) Reports() moderation.Reports              { return s.bind.Review(s.tx) }
func (s Store) Applicants() verification.Applicants      { return s.bind.Applicants(s.tx) }
func (s Store) Jobs() notices.Jobs                       { return s.bind.Jobs(s.tx) }
func (s Store) Requests() erasure.Requests               { return s.bind.Requests(s.tx) }
func (s Store) Verification() verification.Verification  { return s.bind.Verification(s.tx) }
func (s Store) Lifecycle() cases.StaffOperations         { return s.bind.Lifecycle(s.tx) }
func (s Store) Suspension() cases.SuspensionCoordination { return s.bind.Suspension(s.tx) }
func (s Store) Visibility() cases.CaseVisibility         { return s.bind.Visibility(s.tx) }
func (s Store) Proofs() identity.StaffProofs             { return s.bind.Proofs(s.tx) }
func (s Store) Messages() messaging.StaffHistory         { return s.bind.Messages(s.tx) }
func (s Store) Erase() erasure.Erasure                   { return s.bind.Erase(s.tx) }

func (s Store) MessageModeration() messaging.ModerationTarget { return s.bind.MessageModeration(s.tx) }
func (s Store) MessageJobs() cases.MessageJobs                { return s.bind.MessageJobs(s.tx) }
func (s Store) Outreach() notices.CaseOutreach                { return s.bind.Outreach(s.tx) }

func (s Store) MessageInbox() notices.MessageInbox              { return s.bind.MessageInbox(s.tx) }
func (s Store) AccountStatus() identity.AccountModerationTarget { return s.bind.AccountStatus(s.tx) }

func (s Store) TaskResolver() cases.OperatorTaskResolver { return s.bind.TaskResolver(s.tx) }

func (s Store) CaseOutbox() cases.OutboxRequeuer { return s.bind.CaseOutbox(s.tx) }

func (s Store) RegionCoordination() cases.RegionCoordination { return s.bind.RegionCoordination(s.tx) }

func (s Store) ReportMessage() messaging.StaffReportMessage { return s.bind.ReportMessage(s.tx) }

func (s Store) LockReportCaseRegion(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error) {
	return s.Cases().LockReportCaseRegion(ctx, caseID, globalScope, regions)
}

func (s Store) MediaTarget(ctx context.Context, input media.StaffGrantTargetParams) (media.StaffGrantTargetResult, error) {
	return s.bind.MediaGrantTarget(s.tx).MediaTarget(ctx, input)
}

func (s Store) LimitWait(ctx context.Context) error {
	return dbtx.SetLockTimeout(ctx, s.tx)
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
