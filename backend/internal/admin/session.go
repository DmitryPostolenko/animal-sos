package admin

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type staffPrincipal struct {
	ID          pgtype.UUID
	AccountID   pgtype.UUID
	ExpiresAt   time.Time
	StepUpUntil pgtype.Timestamptz
	Roles       []roleScope
	Token       string
}

type pendingStaff struct {
	ID              pgtype.UUID
	AccountID       pgtype.UUID
	ExpiresAt       time.Time
	Attempts        int16
	EncryptedSecret []byte
	RecoveryDigests [][]byte
}

func (s *Service) pendingMFA(ctx context.Context, credentials staffCredentials, tx pgx.Tx) (pendingStaff, []roleScope, error) {
	token := credentials.pending
	var pending pendingStaff
	if token == "" {
		return pending, nil, errAuthRequired
	}
	if err := s.checkCSRF(credentials, token); err != nil {
		return pending, nil, err
	}

	digest := staffTokenHash(token)
	err := postgres.PendingAccount(ctx, tx, digest).Scan(&pending.AccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return pending, nil, errAuthRequired
	}
	if err != nil {
		return pending, nil, err
	}
	roles, err := currentStaff(ctx, tx, pending.AccountID)
	if err != nil {
		return pending, nil, err
	}
	err = postgres.LockPending(ctx, tx, digest, pending.AccountID).Scan(
		&pending.ID, &pending.ExpiresAt, &pending.Attempts, &pending.EncryptedSecret, &pending.RecoveryDigests,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return pending, nil, errAuthRequired
	}
	return pending, roles, err
}

// Lock the account before the session so account suspension and grant revocation
// can invalidate sessions without racing a protected action.
func (s *Service) fullStaff(ctx context.Context, credentials staffCredentials, tx pgx.Tx, write bool) (staffPrincipal, error) {
	principal := staffPrincipal{Token: credentials.session}
	if principal.Token == "" {
		return principal, errAuthRequired
	}
	if write {
		if err := s.checkCSRF(credentials, principal.Token); err != nil {
			return principal, err
		}
	}

	digest := staffTokenHash(principal.Token)
	err := postgres.SessionAccount(ctx, tx, digest).Scan(&principal.AccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return principal, errAuthRequired
	}
	if err != nil {
		return principal, err
	}
	principal.Roles, err = currentStaff(ctx, tx, principal.AccountID)
	if err != nil {
		return principal, err
	}
	err = postgres.LockSession(ctx, tx, digest, principal.AccountID).Scan(&principal.ID, &principal.ExpiresAt, &principal.StepUpUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return principal, errAuthRequired
	}
	return principal, err
}

func (s *Service) advanceEmailChallenge(ctx context.Context,
	ip string,
	token string,
	challengeID pgtype.UUID,
	body map[string]string,
) (string, string, time.Time, error) {
	var state string
	var nextToken string
	var expires time.Time
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var id pgtype.UUID
		err := postgres.LockChallenge(ctx, tx, staffTokenHash(token), challengeID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errChallengeInvalid
		}
		if err != nil {
			return err
		}
		email, err := s.email.Bind(tx).Verify(ctx, value.ID(challengeID), body["code"], ip)
		if err != nil {
			return emailError(err)
		}
		var account pgtype.UUID
		err = postgres.ChallengeAccount(ctx, tx, email).Scan(&account)
		if errors.Is(err, pgx.ErrNoRows) {
			return errChallengeInvalid
		}
		if err != nil {
			return err
		}
		if _, err = currentStaff(ctx, tx, account); errors.Is(err, errAccessDenied) || errors.Is(err, errAuthRequired) {
			return errChallengeInvalid
		} else if err != nil {
			return err
		}
		var enrolled bool
		if err := postgres.HasActiveFactor(ctx, tx, account).Scan(&enrolled); err != nil {
			return err
		}
		state = "enrollment_required"
		if enrolled {
			state = "mfa_required"
		}
		nextToken = newStaffToken()
		expires = time.Now().UTC().Add(pendingTTL)
		// Lock the OTP before promoting the pending row. OTP expiry also
		// locks the challenge first when it cascades to an expired pending row.
		tag, err := postgres.AdvanceChallenge(ctx, tx, id, staffTokenHash(nextToken), account, expires)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errChallengeInvalid
		}
		return nil
	})
	return state, nextToken, expires, err
}

func (s *Service) currentPrincipal(
	ctx context.Context,
	credentials staffCredentials,
) (staffPrincipal, error) {
	var principal staffPrincipal
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		principal, err = s.fullStaff(ctx, credentials, tx, false)
		return err
	})
	return principal, err
}

func (s *Service) endSession(
	ctx context.Context,
	credentials staffCredentials,
) error {

	return s.tx(ctx, func(tx pgx.Tx) error {
		principal, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if _, err := postgres.RevokeSession(ctx, tx, principal.ID); err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: principal.AccountID, TargetID: principal.ID, Action: "sign_out", TargetType: "staff_session",
		})
	})
}

func (s *Service) storeChallenge(ctx context.Context, token, id string, expires time.Time) error {
	_, err := postgres.StartChallenge(ctx, s.db, staffTokenHash(token), readUUID(id), expires)
	return err
}
