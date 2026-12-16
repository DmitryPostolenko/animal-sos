// Package postgres binds the Erasure queue, journal and caller transactions.
package postgres

import (
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/infrastructure/journal"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/infrastructure/postgres"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	delivery "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	workforce "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasurebatch"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasuretracking"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Journal = journal.Journal

func OpenJournal(path string, key [32]byte) (*Journal, error) { return journal.OpenJournal(path, key) }

type Service struct {
	application.Maintenance
	application.Worker
	unit postgres.Unit
}

type Proofs struct {
	Start identity.StartDeletion
	Bind  func(pgx.Tx) identity.VerifyDeletion
}

func New(
	pool *pgxpool.Pool,
	archive *Journal,
	revoker func(pgx.Tx) cases.Revoker,
	jobs func(pgx.Tx) cases.ErasureJobs,
	inbox func(pgx.Tx) delivery.CaseErasureInbox,
	grants func(pgx.Tx) workforce.ErasureGrants,
	photos func(pgx.Tx) media.Erasure,
	accountStatus func(pgx.Tx) identity.ErasureStatusWriter,
	caseAccess func(pgx.Tx) cases.ErasureAccessWriter,
	history func(pgx.Tx) messaging.ErasureHistoryWriter,
	tracking erasuretracking.CleanupUpdate,
	observation erasurebatch.CaseObservationDeletion,
	outbox erasurebatch.CaseOutboxDeletion,
	senderOutbox erasurebatch.SenderOutboxDeletion,
) *Service {
	unit := postgres.Unit{Pool: pool, Revocations: revoker, ErasureJobs: jobs, CaseInbox: inbox, Grants: grants, Media: photos, Identity: accountStatus, CaseAccess: caseAccess, History: history, Tracking: tracking}
	return &Service{
		Maintenance: application.Maintenance{Journal: archive, Mirror: unit.Mirror, Recover: unit.Recover},
		Worker:      application.Worker{Queue: postgres.Queue{Pool: pool, Observation: observation, Outbox: outbox, SenderOutbox: senderOutbox}},
		unit:        unit,
	}
}

func (s *Service) Bind(tx pgx.Tx) contract.Erasure {
	return application.Intake{Store: s.unit.Store(tx), Journal: s.Journal}
}
