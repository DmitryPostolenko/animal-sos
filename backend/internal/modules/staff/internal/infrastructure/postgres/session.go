package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) StartChallenge(ctx context.Context, tokenDigest []byte, challengeID value.ID, expiresAt time.Time) error {
	_, err := s.tx.Exec(ctx, `
		INSERT INTO public.staff_pending (token_digest, challenge_id, stage, expires_at)
		VALUES ($1, $2, 'email', $3)`, tokenDigest, pgtype.UUID(challengeID), expiresAt)
	return err
}

func (s Store) LockChallenge(ctx context.Context, tokenDigest []byte, challengeID value.ID) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `
			SELECT id FROM public.staff_pending
			WHERE token_digest = $1 AND challenge_id = $2 AND stage = 'email'
			  AND expires_at > statement_timestamp()`, tokenDigest, pgtype.UUID(challengeID))
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) ChallengeAccount(ctx context.Context, email string) (value.ID, error) {
	row := s.tx.QueryRow(ctx, "SELECT id FROM public.identity_accounts WHERE email = $1", email)
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) HasActiveFactor(ctx context.Context, account value.ID) (bool, error) {
	row := s.tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM public.staff_factors WHERE account_id = $1)", pgtype.UUID(account))
	var out bool
	err := row.Scan(&out)
	return out, dbtx.Result(err)
}

func (s Store) AdvanceChallenge(ctx context.Context, id value.ID, nextDigest []byte, account value.ID, expires time.Time) (int64, error) {
	tag, err := s.tx.Exec(ctx, `
			UPDATE public.staff_pending
			SET token_digest = $2, account_id = $3, stage = 'mfa', expires_at = $4, challenge_id = NULL
			WHERE id = $1 AND stage = 'email' AND expires_at > statement_timestamp()`, pgtype.UUID(id), nextDigest, pgtype.UUID(account), expires)
	return tag.RowsAffected(), err
}

func (s Store) PendingAccount(ctx context.Context, digest []byte) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT account_id FROM public.staff_pending
		WHERE token_digest = $1 AND stage = 'mfa' AND expires_at > statement_timestamp()`, digest)
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) LockPending(ctx context.Context, digest []byte, accountID value.ID) (application.LockPendingResult, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT id, expires_at, attempts, encrypted_secret, recovery_digests
		FROM public.staff_pending
		WHERE token_digest = $1 AND account_id = $2 AND stage = 'mfa' AND expires_at > statement_timestamp()
		FOR UPDATE`, digest, pgtype.UUID(accountID))
	var out application.LockPendingResult
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.ExpiresAt, &out.Attempts, &out.EncryptedSecret, &out.RecoveryDigests)
	return out, dbtx.Result(err)
}

func (s Store) SessionAccount(ctx context.Context, digest []byte) (value.ID, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT account_id FROM public.staff_sessions
		WHERE token_digest = $1 AND revoked_at IS NULL AND expires_at > statement_timestamp()`, digest)
	var out value.ID
	err := row.Scan((*pgtype.UUID)(&out))
	return out, dbtx.Result(err)
}

func (s Store) LockSession(ctx context.Context, digest []byte, accountID value.ID) (application.LockSessionResult, error) {
	row := s.tx.QueryRow(ctx, `
		SELECT id, expires_at, step_up_until FROM public.staff_sessions
		WHERE token_digest = $1 AND account_id = $2 AND revoked_at IS NULL AND expires_at > statement_timestamp()
		FOR UPDATE`, digest, pgtype.UUID(accountID))
	var out application.LockSessionResult
	err := row.Scan((*pgtype.UUID)(&out.ID), &out.ExpiresAt, &out.StepUpUntil)
	return out, dbtx.Result(err)
}

func (s Store) RevokeSession(ctx context.Context, id value.ID) error {
	_, err := s.tx.Exec(ctx, `
			UPDATE public.staff_sessions SET revoked_at = statement_timestamp(), step_up_until = NULL
			WHERE id = $1`, pgtype.UUID(id))
	return err
}
