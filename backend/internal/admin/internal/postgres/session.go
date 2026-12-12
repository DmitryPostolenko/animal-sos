package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func StartChallenge(ctx context.Context, pool *pgxpool.Pool, tokenDigest []byte, challengeID pgtype.UUID, expiresAt time.Time) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, `
		INSERT INTO public.staff_pending (token_digest, challenge_id, stage, expires_at)
		VALUES ($1, $2, 'email', $3)`, tokenDigest, challengeID, expiresAt)
}

func LockChallenge(ctx context.Context, tx pgx.Tx, tokenDigest []byte, challengeID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
			SELECT id FROM public.staff_pending
			WHERE token_digest = $1 AND challenge_id = $2 AND stage = 'email'
			  AND expires_at > statement_timestamp()`, tokenDigest, challengeID)
}

func ChallengeAccount(ctx context.Context, tx pgx.Tx, email string) pgx.Row {
	return tx.QueryRow(ctx, "SELECT id FROM public.identity_accounts WHERE email = $1", email)
}

func HasActiveFactor(ctx context.Context, tx pgx.Tx, account pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM public.staff_factors WHERE account_id = $1)", account)
}

func AdvanceChallenge(ctx context.Context, tx pgx.Tx, id pgtype.UUID, nextDigest []byte, account pgtype.UUID, expires time.Time) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
			UPDATE public.staff_pending
			SET token_digest = $2, account_id = $3, stage = 'mfa', expires_at = $4, challenge_id = NULL
			WHERE id = $1 AND stage = 'email' AND expires_at > statement_timestamp()`, id, nextDigest, account, expires)
}

func PendingAccount(ctx context.Context, tx pgx.Tx, digest []byte) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT account_id FROM public.staff_pending
		WHERE token_digest = $1 AND stage = 'mfa' AND expires_at > statement_timestamp()`, digest)
}

func LockPending(ctx context.Context, tx pgx.Tx, digest []byte, accountID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT id, expires_at, attempts, encrypted_secret, recovery_digests
		FROM public.staff_pending
		WHERE token_digest = $1 AND account_id = $2 AND stage = 'mfa' AND expires_at > statement_timestamp()
		FOR UPDATE`, digest, accountID)
}

func SessionAccount(ctx context.Context, tx pgx.Tx, digest []byte) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT account_id FROM public.staff_sessions
		WHERE token_digest = $1 AND revoked_at IS NULL AND expires_at > statement_timestamp()`, digest)
}

func LockSession(ctx context.Context, tx pgx.Tx, digest []byte, accountID pgtype.UUID) pgx.Row {
	return tx.QueryRow(ctx, `
		SELECT id, expires_at, step_up_until FROM public.staff_sessions
		WHERE token_digest = $1 AND account_id = $2 AND revoked_at IS NULL AND expires_at > statement_timestamp()
		FOR UPDATE`, digest, accountID)
}

func RevokeSession(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (pgconn.CommandTag, error) {
	return tx.Exec(ctx, `
			UPDATE public.staff_sessions SET revoked_at = statement_timestamp(), step_up_until = NULL
			WHERE id = $1`, id)
}
