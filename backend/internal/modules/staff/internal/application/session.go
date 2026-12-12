package application

import (
	"context"
	"errors"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Principal struct {
	ID          value.ID
	AccountID   value.ID
	ExpiresAt   time.Time
	StepUpUntil *time.Time
	Roles       []RoleScope
	Token       string
}

type pendingStaff struct {
	ID              value.ID
	AccountID       value.ID
	ExpiresAt       time.Time
	Attempts        int16
	EncryptedSecret []byte
	RecoveryDigests [][]byte
}

func (s Sessions) pendingMFA(ctx context.Context, credentials Credentials, tx SessionsStore) (pendingStaff, []RoleScope, error) {
	token := credentials.Pending
	var pending pendingStaff
	if token == "" {
		return pending, nil, errAuthRequired
	}
	if err := s.CheckCSRF(credentials, token); err != nil {
		return pending, nil, err
	}

	digest := staffTokenHash(token)
	pendingAccountValue, err := tx.PendingAccount(ctx, digest)
	pending.AccountID = pendingAccountValue
	if errors.Is(err, value.ErrMissing) {
		return pending, nil, errAuthRequired
	}
	if err != nil {
		return pending, nil, err
	}
	roles, err := currentStaff(ctx, tx, pending.AccountID)
	if err != nil {
		return pending, nil, err
	}
	lockPendingRow, err := tx.LockPending(ctx, digest, pending.AccountID)
	pending.ID = lockPendingRow.ID
	pending.ExpiresAt = lockPendingRow.ExpiresAt
	pending.Attempts = lockPendingRow.Attempts
	pending.EncryptedSecret = lockPendingRow.EncryptedSecret
	pending.RecoveryDigests = lockPendingRow.RecoveryDigests
	if errors.Is(err, value.ErrMissing) {
		return pending, nil, errAuthRequired
	}
	return pending, roles, err
}

// Lock the account before the session so account suspension and grant revocation
// can invalidate sessions without racing a protected action.
func (s Access) fullStaff(ctx context.Context, credentials Credentials, tx AccessStore, write bool) (Principal, error) {
	principal := Principal{Token: credentials.Session}
	if principal.Token == "" {
		return principal, errAuthRequired
	}
	if write {
		if err := s.CheckCSRF(credentials, principal.Token); err != nil {
			return principal, err
		}
	}

	digest := staffTokenHash(principal.Token)
	sessionAccountValue, err := tx.SessionAccount(ctx, digest)
	principal.AccountID = sessionAccountValue
	if errors.Is(err, value.ErrMissing) {
		return principal, errAuthRequired
	}
	if err != nil {
		return principal, err
	}
	principal.Roles, err = currentStaff(ctx, tx, principal.AccountID)
	if err != nil {
		return principal, err
	}
	lockSessionRow, err := tx.LockSession(ctx, digest, principal.AccountID)
	principal.ID = lockSessionRow.ID
	principal.ExpiresAt = lockSessionRow.ExpiresAt
	principal.StepUpUntil = lockSessionRow.StepUpUntil
	if errors.Is(err, value.ErrMissing) {
		return principal, errAuthRequired
	}
	return principal, err
}

func (s Sessions) AdvanceEmailChallenge(ctx context.Context,
	ip string,
	token string,
	challengeID value.ID,
	body map[string]string,
) (string, string, time.Time, error) {
	var state string
	var nextToken string
	var expires time.Time
	err := s.Work(ctx, func(ctx context.Context, tx SessionsStore) error {
		id, err := tx.LockChallenge(ctx, staffTokenHash(token), challengeID)
		if errors.Is(err, value.ErrMissing) {
			return ErrChallengeInvalid
		}
		if err != nil {
			return err
		}
		email, err := tx.Proofs().Verify(ctx, challengeID, body["code"], ip)
		if err != nil {
			return err
		}
		account, err := tx.ChallengeAccount(ctx, email)
		if errors.Is(err, value.ErrMissing) {
			return ErrChallengeInvalid
		}
		if err != nil {
			return err
		}
		if _, err = currentStaff(ctx, tx, account); errors.Is(err, errAccessDenied) || errors.Is(err, errAuthRequired) {
			return ErrChallengeInvalid
		} else if err != nil {
			return err
		}
		enrolled, err := tx.HasActiveFactor(ctx, account)
		if err != nil {
			return err
		}
		state = "enrollment_required"
		if enrolled {
			state = "mfa_required"
		}
		nextToken = s.Keys.Token()
		expires = s.Now().UTC().Add(pendingTTL)
		// Lock the OTP before promoting the pending row. OTP expiry also
		// locks the challenge first when it cascades to an expired pending row.
		tag, err := tx.AdvanceChallenge(ctx, id, staffTokenHash(nextToken), account, expires)
		if err != nil {
			return err
		}
		if tag != 1 {
			return ErrChallengeInvalid
		}
		return nil
	})
	return state, nextToken, expires, err
}

func (s Sessions) CurrentPrincipal(
	ctx context.Context,
	credentials Credentials,
) (Principal, error) {
	var principal Principal
	err := s.Work(ctx, func(ctx context.Context, tx SessionsStore) error {
		var err error
		principal, err = s.fullStaff(ctx, credentials, tx, false)
		return err
	})
	return principal, err
}

func (s Sessions) EndSession(
	ctx context.Context,
	credentials Credentials,
) error {

	return s.Work(ctx, func(ctx context.Context, tx SessionsStore) error {
		principal, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if err := tx.RevokeSession(ctx, principal.ID); err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: principal.AccountID, TargetID: principal.ID, Action: "sign_out", TargetType: "staff_session",
		})
	})
}

func (s Sessions) Challenge(ctx context.Context, email, locale, ip string) (identity.EmailChallenge, string, error) {
	challenge, err := s.Start(ctx, email, locale, ip)
	if err != nil {
		return identity.EmailChallenge{}, "", err
	}
	token := s.Keys.Token()
	err = s.Work(ctx, func(ctx context.Context, tx SessionsStore) error {
		return tx.StartChallenge(ctx, staffTokenHash(token), ParseID(challenge.ID), challenge.ExpiresAt)
	})
	if err != nil {
		return identity.EmailChallenge{}, "", err
	}
	return challenge, token, nil
}
