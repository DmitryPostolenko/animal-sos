package admin

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type staffFactor struct {
	secret      []byte
	lastCounter int64
	recovery    [][]byte
}

func (s *Service) enroll(c *gin.Context) {
	ctx := c.Request.Context()
	var expires time.Time
	var secret string
	codes := make([]string, 10)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		pending, _, err := s.pendingMFA(c, tx)
		if err != nil {
			return err
		}
		if pending.Attempts >= 5 {
			return errMfaInvalid
		}
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM public.staff_factors WHERE account_id = $1)", pending.AccountID).Scan(&exists); err != nil {
			return err
		}
		if exists || pending.EncryptedSecret != nil {
			return errEnrollmentConflict
		}
		var seed [20]byte
		rand.Read(seed[:])
		secret = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(seed[:])
		digests := make([][]byte, len(codes))
		for i := range codes {
			var proof [18]byte
			rand.Read(proof[:])
			codes[i] = base64.RawURLEncoding.EncodeToString(proof[:])
			digests[i] = s.recoveryDigest(pending.AccountID, codes[i])
		}
		encrypted := s.factorCipher.Seal(nil, nil, seed[:], pending.AccountID.Bytes[:])
		expires = pending.ExpiresAt
		_, err = tx.Exec(ctx, `
			UPDATE public.staff_pending SET encrypted_secret = $2, recovery_digests = $3 WHERE id = $1`,
			pending.ID, encrypted, digests)
		return err
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"setup_secret": secret, "recovery_codes": codes, "expires_at": expires})
}

func (s *Service) verifyMFA(c *gin.Context) {
	body, ok := staffStrings(c, "code", "recovery_code")
	code, recovery := body["code"], body["recovery_code"]
	if !ok || len(body) != 1 || (!otpPattern.MatchString(code) && !validRecovery(recovery)) {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	var principal staffPrincipal
	err := s.tx(ctx, func(tx pgx.Tx) error {
		pending, roles, err := s.pendingMFA(c, tx)
		if errors.Is(err, errAuthRequired) {
			return errMfaInvalid
		}
		if err != nil {
			return err
		}
		if pending.Attempts >= 5 {
			return errMfaInvalid
		}
		if err := s.email.ReserveStaffFactorAttempt(ctx, tx, pending.AccountID, pending.ID); err != nil {
			return emailError(err)
		}
		if _, err := tx.Exec(ctx, "UPDATE public.staff_pending SET attempts = attempts + 1 WHERE id = $1", pending.ID); err != nil {
			return err
		}
		factor, err := readFactor(ctx, tx, pending.AccountID)
		enrolling := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !enrolling {
			return err
		}
		if enrolling {
			if pending.EncryptedSecret == nil || recovery != "" {
				return errMfaInvalid
			}
			factor = staffFactor{secret: pending.EncryptedSecret, lastCounter: -1, recovery: pending.RecoveryDigests}
		}
		if err := s.checkFactor(&factor, pending.AccountID, code, recovery); err != nil {
			return err
		}
		if enrolling {
			_, err = tx.Exec(ctx, `
				INSERT INTO public.staff_factors (account_id, encrypted_secret, last_counter, recovery_digests)
				VALUES ($1, $2, $3, $4)`, pending.AccountID, factor.secret, factor.lastCounter, factor.recovery)
		} else {
			err = saveFactorProof(ctx, tx, pending.AccountID, factor)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM public.staff_pending WHERE id = $1", pending.ID); err != nil {
			return err
		}
		principal = staffPrincipal{
			AccountID: pending.AccountID, Roles: roles, Token: newStaffToken(), ExpiresAt: time.Now().UTC().Add(sessionTTL),
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.staff_sessions (account_id, token_digest, expires_at)
			VALUES ($1, $2, $3) RETURNING id`, principal.AccountID, staffTokenHash(principal.Token), principal.ExpiresAt).Scan(&principal.ID); err != nil {
			return err
		}
		if enrolling {
			if err := insertAudit(ctx, tx, auditEntry{
				ActorID: principal.AccountID, TargetID: principal.ID, Action: "mfa_enroll", TargetType: "staff_session",
			}); err != nil {
				return err
			}
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: principal.AccountID, TargetID: principal.ID, Action: "sign_in", TargetType: "staff_session",
		})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	setStaffCookie(c, sessionCookie, principal.Token, principal.ExpiresAt)
	setStaffCookie(c, pendingCookie, "", time.Time{})
	c.JSON(http.StatusOK, s.sessionView(principal))
}

func (s *Service) stepUp(c *gin.Context) {
	body, ok := staffStrings(c, "code")
	if !ok || !otpPattern.MatchString(body["code"]) {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	var expires time.Time
	err := s.tx(ctx, func(tx pgx.Tx) error {
		principal, err := s.fullStaff(c, tx, true)
		if err != nil {
			return err
		}
		if err := s.email.ReserveStaffFactorAttempt(ctx, tx, principal.AccountID, principal.ID); err != nil {
			return emailError(err)
		}
		factor, err := readFactor(ctx, tx, principal.AccountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errMfaInvalid
		}
		if err != nil {
			return err
		}
		if err := s.checkFactor(&factor, principal.AccountID, body["code"], ""); err != nil {
			return err
		}
		if err := saveFactorProof(ctx, tx, principal.AccountID, factor); err != nil {
			return err
		}
		expires = time.Now().UTC().Add(stepUpTTL)
		if expires.After(principal.ExpiresAt) {
			expires = principal.ExpiresAt
		}
		if _, err := tx.Exec(ctx, "UPDATE public.staff_sessions SET step_up_until = $2 WHERE id = $1", principal.ID, expires); err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: principal.AccountID, TargetID: principal.ID, Action: "step_up", TargetType: "staff_session",
		})
	})
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"expires_at": expires})
}

func validRecovery(code string) bool {
	n := utf8.RuneCountInString(code)
	return n >= 16 && n <= 64
}

func readFactor(ctx context.Context, tx pgx.Tx, account pgtype.UUID) (staffFactor, error) {
	var factor staffFactor
	err := tx.QueryRow(ctx, `
		SELECT encrypted_secret, last_counter, recovery_digests
		FROM public.staff_factors WHERE account_id = $1 FOR UPDATE`, account).
		Scan(&factor.secret, &factor.lastCounter, &factor.recovery)
	return factor, err
}

func saveFactorProof(ctx context.Context, tx pgx.Tx, account pgtype.UUID, factor staffFactor) error {
	_, err := tx.Exec(ctx, `
		UPDATE public.staff_factors SET last_counter = $2, recovery_digests = $3
		WHERE account_id = $1`, account, factor.lastCounter, factor.recovery)
	return err
}

func (s *Service) recoveryDigest(account pgtype.UUID, code string) []byte {
	data := make([]byte, 0, len(account.Bytes)+len(code))
	data = append(data, account.Bytes[:]...)
	data = append(data, code...)
	return s.staffDigest("staff-recovery", data)
}

func (s *Service) checkFactor(factor *staffFactor, account pgtype.UUID, code, recovery string) error {
	if recovery != "" {
		digest := s.recoveryDigest(account, recovery)
		for i, stored := range factor.recovery {
			if hmac.Equal(digest, stored) {
				factor.recovery = append(factor.recovery[:i], factor.recovery[i+1:]...)
				return nil
			}
		}
		return errMfaInvalid
	}
	secret, err := s.factorCipher.Open(nil, nil, factor.secret, account.Bytes[:])
	if err != nil {
		return err
	}
	nowCounter := time.Now().Unix() / 30
	for _, counter := range []int64{nowCounter, nowCounter - 1, nowCounter + 1} {
		if counter > factor.lastCounter && hmac.Equal([]byte(code), []byte(totp(secret, counter))) {
			factor.lastCounter = counter
			return nil
		}
	}
	return errMfaInvalid
}

// TOTP uses HOTP with a 30-second counter and six digits.
func totp(secret []byte, counter int64) string {
	var input [8]byte
	binary.BigEndian.PutUint64(input[:], uint64(counter))
	mac := hmac.New(sha1.New, secret)
	mac.Write(input[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0xf
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fff_ffff
	return fmt.Sprintf("%06d", value%1_000_000)
}
