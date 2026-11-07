package admin

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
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

func (s *Service) challenge(c *gin.Context) {
	if !s.sameOrigin(c) {
		writeStaffError(c, errCSRFInvalid)
		return
	}
	body, ok := staffStrings(c, "email", "locale")
	if !ok {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	challenge, err := s.email.StartStaffEmail(ctx, body["email"], body["locale"], c.ClientIP())
	if err != nil {
		writeStaffError(c, emailError(err))
		return
	}
	token := newStaffToken()
	_, err = s.db.Exec(ctx, `
		INSERT INTO public.staff_pending (token_digest, challenge_id, stage, expires_at)
		VALUES ($1, $2, 'email', $3)`, staffTokenHash(token), readUUID(challenge.ID), challenge.ExpiresAt)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, pendingCookie, token, challenge.ExpiresAt)
	c.JSON(http.StatusAccepted, gin.H{
		"challenge_id": challenge.ID, "expires_at": challenge.ExpiresAt,
		"resend_after": challenge.ResendAfter, "csrf_token": s.csrf(token),
	})
}

func (s *Service) verifyEmail(c *gin.Context) {
	body, ok := staffStrings(c, "challenge_id", "code")
	challengeID := readUUID(body["challenge_id"])
	if !ok || !challengeID.Valid || !otpPattern.MatchString(body["code"]) {
		writeStaffError(c, errInvalidInput)
		return
	}
	token := readStaffCookie(c, pendingCookie)
	if token == "" {
		writeStaffError(c, errChallengeInvalid)
		return
	}
	if err := s.checkCSRF(c, token); err != nil {
		writeStaffError(c, err)
		return
	}

	ctx := c.Request.Context()
	var nextToken, state string
	var expires time.Time
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var id pgtype.UUID
		err := tx.QueryRow(ctx, `
			SELECT id FROM public.staff_pending
			WHERE token_digest = $1 AND challenge_id = $2 AND stage = 'email'
			  AND expires_at > statement_timestamp()`, staffTokenHash(token), challengeID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errChallengeInvalid
		}
		if err != nil {
			return err
		}
		email, err := s.email.VerifyStaffEmail(ctx, tx, challengeID, body["code"], c.ClientIP())
		if err != nil {
			return emailError(err)
		}
		var account pgtype.UUID
		err = tx.QueryRow(ctx, "SELECT id FROM public.identity_accounts WHERE email = $1", email).Scan(&account)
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
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM public.staff_factors WHERE account_id = $1)", account).Scan(&enrolled); err != nil {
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
		tag, err := tx.Exec(ctx, `
			UPDATE public.staff_pending
			SET token_digest = $2, account_id = $3, stage = 'mfa', expires_at = $4, challenge_id = NULL
			WHERE id = $1 AND stage = 'email' AND expires_at > statement_timestamp()`,
			id, staffTokenHash(nextToken), account, expires)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errChallengeInvalid
		}
		return nil
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, pendingCookie, nextToken, expires)
	c.JSON(http.StatusOK, gin.H{"state": state, "expires_at": expires, "csrf_token": s.csrf(nextToken)})
}

func (s *Service) pendingMFA(c *gin.Context, tx pgx.Tx) (pendingStaff, []roleScope, error) {
	token := readStaffCookie(c, pendingCookie)
	var pending pendingStaff
	if token == "" {
		return pending, nil, errAuthRequired
	}
	if err := s.checkCSRF(c, token); err != nil {
		return pending, nil, err
	}
	ctx := c.Request.Context()
	digest := staffTokenHash(token)
	err := tx.QueryRow(ctx, `
		SELECT account_id FROM public.staff_pending
		WHERE token_digest = $1 AND stage = 'mfa' AND expires_at > statement_timestamp()`, digest).Scan(&pending.AccountID)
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
	err = tx.QueryRow(ctx, `
		SELECT id, expires_at, attempts, encrypted_secret, recovery_digests
		FROM public.staff_pending
		WHERE token_digest = $1 AND account_id = $2 AND stage = 'mfa' AND expires_at > statement_timestamp()
		FOR UPDATE`, digest, pending.AccountID).Scan(
		&pending.ID, &pending.ExpiresAt, &pending.Attempts, &pending.EncryptedSecret, &pending.RecoveryDigests,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return pending, nil, errAuthRequired
	}
	return pending, roles, err
}

// Lock the account before the session so account suspension and grant revocation
// can invalidate sessions without racing a protected action.
func (s *Service) fullStaff(c *gin.Context, tx pgx.Tx, write bool) (staffPrincipal, error) {
	principal := staffPrincipal{Token: readStaffCookie(c, sessionCookie)}
	if principal.Token == "" {
		return principal, errAuthRequired
	}
	if write {
		if err := s.checkCSRF(c, principal.Token); err != nil {
			return principal, err
		}
	}
	ctx := c.Request.Context()
	digest := staffTokenHash(principal.Token)
	err := tx.QueryRow(ctx, `
		SELECT account_id FROM public.staff_sessions
		WHERE token_digest = $1 AND revoked_at IS NULL AND expires_at > statement_timestamp()`, digest).Scan(&principal.AccountID)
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
	err = tx.QueryRow(ctx, `
		SELECT id, expires_at, step_up_until FROM public.staff_sessions
		WHERE token_digest = $1 AND account_id = $2 AND revoked_at IS NULL AND expires_at > statement_timestamp()
		FOR UPDATE`, digest, principal.AccountID).Scan(&principal.ID, &principal.ExpiresAt, &principal.StepUpUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return principal, errAuthRequired
	}
	return principal, err
}

func (s *Service) sessionView(principal staffPrincipal) gin.H {
	return gin.H{
		"user_id": principal.AccountID.String(), "roles": principal.Roles,
		"expires_at": principal.ExpiresAt, "csrf_token": s.csrf(principal.Token),
	}
}

func (s *Service) me(c *gin.Context) {
	var principal staffPrincipal
	err := s.tx(c.Request.Context(), func(tx pgx.Tx) error {
		var err error
		principal, err = s.fullStaff(c, tx, false)
		return err
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, s.sessionView(principal))
}

func (s *Service) logout(c *gin.Context) {
	ctx := c.Request.Context()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		principal, err := s.fullStaff(c, tx, true)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE public.staff_sessions SET revoked_at = statement_timestamp(), step_up_until = NULL
			WHERE id = $1`, principal.ID); err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: principal.AccountID, TargetID: principal.ID, Action: "sign_out", TargetType: "staff_session",
		})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, sessionCookie, "", time.Time{})
	c.Status(http.StatusNoContent)
}
