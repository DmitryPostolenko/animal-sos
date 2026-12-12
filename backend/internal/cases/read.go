package cases

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/jackc/pgx/v5/pgtype"
)

type authorizedRead func(context.Context, *sqlc.Queries, pgtype.UUID) (any, error)

func (s *Handler) readAuthorized(ctx context.Context, credentials identity.Credentials, requiredAuth bool, read authorizedRead) (any, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	var actor pgtype.UUID
	if requiredAuth || credentials.Supplied() {
		accountID, err := s.auth(tx).Account(ctx, credentials)
		actor = pgtype.UUID(accountID)
		if err != nil {
			return nil, err
		}
	}
	result, err := read(ctx, q, actor)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}
