package postgres

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/application"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	delivery "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	workforce "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasuretracking"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Unit binds every port to the transaction used by the operation.
type Unit struct {
	Pool        *pgxpool.Pool
	Revocations func(pgx.Tx) cases.Revoker
	ErasureJobs func(pgx.Tx) cases.ErasureJobs
	CaseInbox   func(pgx.Tx) delivery.CaseErasureInbox
	Grants      func(pgx.Tx) workforce.ErasureGrants
	Media       func(pgx.Tx) media.Erasure
	Identity    func(pgx.Tx) identity.ErasureStatusWriter
	CaseAccess  func(pgx.Tx) cases.ErasureAccessWriter
	History     func(pgx.Tx) messaging.ErasureHistoryWriter
	Tracking    erasuretracking.CleanupUpdate
}

func (u Unit) Store(tx pgx.Tx) Store {
	return Bind(tx, u.Revocations(tx), u.ErasureJobs(tx), u.CaseInbox(tx), u.Grants(tx), u.Media(tx), u.Identity(tx), u.CaseAccess(tx), u.History(tx), u.Tracking)
}

func (u Unit) Mirror(ctx context.Context, apply func(context.Context, application.MirrorStore) error) error {
	return unitofwork.Run(ctx, u.Pool, func(ctx context.Context, tx pgx.Tx) error { return apply(ctx, u.Store(tx)) })
}

// Offline journal replay must see a consistent recovery snapshot.
func (u Unit) Recover(ctx context.Context, apply func(context.Context, application.ReplayStore) error) error {
	return pgx.BeginTxFunc(ctx, u.Pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error { return apply(ctx, u.Store(tx)) })
}

func (u Unit) Confirmation(proofs func(pgx.Tx) identity.VerifyDeletion, erase func(pgx.Tx) contract.Erasure) application.ConfirmationWork {
	return func(ctx context.Context, apply func(context.Context, identity.VerifyDeletion, contract.Erasure) error) error {
		return unitofwork.Run(ctx, u.Pool, func(ctx context.Context, tx pgx.Tx) error {
			err := apply(ctx, proofs(tx), erase(tx))
			if denial, ok := err.(*identity.Failure); ok && denial != identity.ErrUnavailable {
				return unitofwork.CommitDenial(denial)
			}
			return err
		})
	}
}
