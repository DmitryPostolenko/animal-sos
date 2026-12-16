package staff

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) LockDeletionAccount(ctx context.Context, id value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `SELECT a.id FROM public.identity_accounts a WHERE a.id=$1
				AND (a.status IN ('active','suspended') OR EXISTS
				  (SELECT 1 FROM public.deletion_jobs j WHERE j.account_id=a.id)) FOR NO KEY UPDATE`, pgtype.UUID(id))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) LockDeletionCase(ctx context.Context, id value.ID) (contract.StaffLockDeletionCaseResult, error) {
	row := s.tx.QueryRow(ctx, "SELECT region_id,version FROM public.cases WHERE id=$1 FOR UPDATE", pgtype.UUID(id))
	var out contract.StaffLockDeletionCaseResult
	err := row.Scan((*pgtype.UUID)(&out.Region), &out.Current)
	return out, dbtx.Result(err)
}
