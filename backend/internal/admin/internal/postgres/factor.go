package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func HasFactor(ctx context.Context, tx pgx.Tx, accountID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM public.staff_factors WHERE account_id = $1)", accountID)
}

func StageFactor(ctx context.Context, tx pgx.Tx, id pgtype.UUID, encrypted []byte, digests [][]byte) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
			UPDATE public.staff_pending SET encrypted_secret = $2, recovery_digests = $3 WHERE id = $1`, id, encrypted, digests)
}

func CountFactorAttempt(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "UPDATE public.staff_pending SET attempts = attempts + 1 WHERE id = $1", id)
}

func InsertFactor(ctx context.Context, tx pgx.Tx, accountID pgtype.UUID, secret []byte, lastCounter int64, recovery [][]byte) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
				INSERT INTO public.staff_factors (account_id, encrypted_secret, last_counter, recovery_digests)
				VALUES ($1, $2, $3, $4)`, accountID, secret, lastCounter, recovery)
}

func ClearPending(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "DELETE FROM public.staff_pending WHERE id = $1", id)
}

func CreateSession(ctx context.Context, tx pgx.Tx, accountID pgtype.UUID, tokenDigest []byte, expiresAt time.Time) pgx.Row {
	return tx.QueryRow(ctx, `
			INSERT INTO public.staff_sessions (account_id, token_digest, expires_at)
			VALUES ($1, $2, $3) RETURNING id`, accountID, tokenDigest, expiresAt)
}

func RefreshStepUp(ctx context.Context, tx pgx.Tx, id pgtype.UUID, expires time.Time) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, "UPDATE public.staff_sessions SET step_up_until = $2 WHERE id = $1", id, expires)
}

func LockFactor(ctx context.Context, tx pgx.Tx, account pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT encrypted_secret, last_counter, recovery_digests
		FROM public.staff_factors WHERE account_id = $1 FOR UPDATE`, account)
}

func RecordFactorProof(ctx context.Context, tx pgx.Tx, account pgtype.UUID, lastCounter int64, recovery [][]byte) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
		UPDATE public.staff_factors SET last_counter = $2, recovery_digests = $3
		WHERE account_id = $1`, account, lastCounter, recovery)
}
