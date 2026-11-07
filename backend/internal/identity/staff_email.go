package identity

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// StartStaffEmail issues a staff-purpose challenge without creating an account.
func (s *Service) StartStaffEmail(ctx context.Context, email, locale, ip string) (EmailChallenge, error) {
	normalized, ok := NormalizeEmail(email)
	if !ok || !validLocale(locale) {
		return EmailChallenge{}, errInvalidInput
	}
	return s.startEmailChallenge(ctx, normalized, locale, ip, pgtype.UUID{}, "staff")
}

// VerifyStaffEmail verifies and consumes staff email proof in the caller's transaction.
func (s *Service) VerifyStaffEmail(ctx context.Context, tx pgx.Tx, id pgtype.UUID, code, ip string) (string, error) {
	q := s.q.WithTx(tx)
	scope := rateScope{key: s.keyedDigest("verify-ip", []byte(ip)), limit: s.cfg.IPVerificationsPerHour}
	if _, err := reserveRateEvents(ctx, q, []rateScope{scope}); err != nil {
		return "", err
	}
	stored, err := s.lockEmailProof(ctx, q, id, code, "staff")
	if err != nil {
		return "", err
	}
	err = q.ConsumeIdentityChallenge(ctx, sqlc.ConsumeIdentityChallengeParams{ID: id, ConsumedAt: now()})
	return stored.Email, err
}

// ReserveStaffFactorAttempt applies additional session and account limits.
func (s *Service) ReserveStaffFactorAttempt(ctx context.Context, tx pgx.Tx, account, session pgtype.UUID) error {
	scopes := []rateScope{
		{key: s.keyedDigest("staff-factor-account", account.Bytes[:]), limit: 30},
		{key: s.keyedDigest("staff-factor-session", session.Bytes[:]), limit: 10},
	}
	_, err := reserveRateEvents(ctx, s.q.WithTx(tx), scopes)
	return err
}

// EmailProblem exposes safe wire metadata for a rejected identity operation.
func EmailProblem(err error) (status int, code string, retryAfter int) {
	var problem *requestError
	if errors.As(err, &problem) {
		return problem.status, problem.code, problem.retryAfter
	}
	return 0, "", 0
}
