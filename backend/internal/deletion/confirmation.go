package deletion

import (
	"context"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Proofs struct {
	Start identity.StartDeletion
	Bind  func(pgx.Tx) identity.VerifyDeletion
}

func (s *Service) confirmProof(ctx context.Context, in identity.Erasure, auth Proofs, id value.ID, code string) (Receipt, error) {
	var receipt Receipt
	err := unitofwork.Run(ctx, s.db, func(ctx context.Context, tx pgx.Tx) error {
		account, err := auth.Bind(tx)(ctx, in, id, code)
		if err != nil {
			if denial, ok := err.(*identity.Failure); ok && denial != identity.ErrUnavailable {
				return unitofwork.CommitDenial(denial)
			}
			return err
		}
		receipt, err = s.StartAccountTx(ctx, tx, pgtype.UUID(account))
		return err
	})
	if err != nil {
		return Receipt{}, err
	}
	return receipt, nil
}
