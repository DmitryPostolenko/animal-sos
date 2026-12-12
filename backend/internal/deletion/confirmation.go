package deletion

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) confirmProof(ctx context.Context, credentials identity.Credentials, deviceIDs []string, ip string, auth *identity.Service, mobile bool, id pgtype.UUID, code string) (Receipt, error) {
	var receipt Receipt
	var denial error
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		account, err := auth.VerifyDeletionInTx(ctx, credentials, deviceIDs, ip, tx, mobile, id, code)
		if err != nil {
			if status, _, _ := identity.Problem(err); status >= 400 && status < 500 {
				// Commit failed proof attempts and rate reservations before replying.
				denial = err
				return nil
			}
			return err
		}
		receipt, err = s.StartAccountTx(ctx, tx, account)
		return err
	})
	if err != nil {
		return Receipt{}, err
	}
	return receipt, denial
}
