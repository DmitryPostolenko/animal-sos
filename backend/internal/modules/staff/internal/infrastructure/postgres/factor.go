package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) HasFactor(ctx context.Context, accountID value.ID) (bool, error) {
	row := s.tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM public.staff_factors WHERE account_id = $1)", pgtype.UUID(accountID))
	var out bool
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) StageFactor(ctx context.Context, id value.ID, encrypted []byte, digests [][]byte) error {
	_, err := s.tx.Exec(ctx, `
			UPDATE public.staff_pending SET encrypted_secret = $2, recovery_digests = $3 WHERE id = $1`, pgtype.UUID(id), encrypted, digests)
	return err
}

func (s Store) CountFactorAttempt(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, "UPDATE public.staff_pending SET attempts = attempts + 1 WHERE id = $1", pgtype.UUID(id))
	return err
}

func (s Store) InsertFactor(ctx context.Context, accountID value.ID, secret []byte, lastCounter int64, recovery [][]byte) error {
	_, err := s.tx.Exec(ctx, `
				INSERT INTO public.staff_factors (account_id, encrypted_secret, last_counter, recovery_digests)
				VALUES ($1, $2, $3, $4)`, pgtype.UUID(accountID), secret, lastCounter, recovery)
	return err
}

func (s Store) ClearPending(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, "DELETE FROM public.staff_pending WHERE id = $1", pgtype.UUID(id))
	return err
}

func (s Store) CreateSession(ctx context.Context, accountID value.ID, tokenDigest []byte, expiresAt time.Time) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `
			INSERT INTO public.staff_sessions (account_id, token_digest, expires_at)
			VALUES ($1, $2, $3) RETURNING id`, pgtype.UUID(accountID), tokenDigest, expiresAt)
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) RefreshStepUp(ctx context.Context, id value.ID, expires time.Time) error {
	_, err := s.tx.Exec(ctx, "UPDATE public.staff_sessions SET step_up_until = $2 WHERE id = $1", pgtype.UUID(id), expires)
	return err
}

func (s Store) LockFactor(ctx context.Context, account value.ID) (application.LockFactorResult, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT encrypted_secret, last_counter, recovery_digests
		FROM public.staff_factors WHERE account_id = $1 FOR UPDATE`, pgtype.UUID(account))
	var out application.LockFactorResult
	err := row.Scan(&out.Secret, &out.LastCounter, &out.Recovery)
	return out, dbtx.Result(err)
}

func (s Store) RecordFactorProof(ctx context.Context, account value.ID, lastCounter int64, recovery [][]byte) error {
	_, err := s.tx.Exec(ctx, `
		UPDATE public.staff_factors SET last_counter = $2, recovery_digests = $3
		WHERE account_id = $1`, pgtype.UUID(account), lastCounter, recovery)
	return err
}
