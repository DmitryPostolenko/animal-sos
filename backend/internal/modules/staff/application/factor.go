package application

import (
	"context"
	"crypto/hmac"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type staffFactor struct {
	secret      []byte
	lastCounter int64
	recovery    [][]byte
}

func ValidRecovery(code string) bool {
	n := utf8.RuneCountInString(code)
	return n >= 16 && n <= 64
}

func readFactor(ctx context.Context, tx SessionsStore, account value.ID) (staffFactor, error) {
	var factor staffFactor
	lockFactorRow, err := tx.LockFactor(ctx, account)
	factor.secret = lockFactorRow.Secret
	factor.lastCounter = lockFactorRow.LastCounter
	factor.recovery = lockFactorRow.Recovery
	return factor, err
}

func saveFactorProof(ctx context.Context, tx SessionsStore, account value.ID, factor staffFactor) error {
	return tx.RecordFactorProof(ctx, account, factor.lastCounter, factor.recovery)
}

func (s Sessions) recoveryDigest(account value.ID, code string) []byte {
	data := make([]byte, 0, len(account.Bytes)+len(code))
	data = append(data, account.Bytes[:]...)
	data = append(data, code...)
	return s.Digest("staff-recovery", data)
}

func (s Sessions) checkFactor(factor *staffFactor, account value.ID, code, recovery string) error {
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
	secret, err := s.Keys.Open(account, factor.secret)
	if err != nil {
		return err
	}
	nowCounter := s.Now().Unix() / 30
	for _, counter := range []int64{nowCounter, nowCounter - 1, nowCounter + 1} {
		if counter > factor.lastCounter && hmac.Equal([]byte(code), []byte(s.Keys.TOTP(secret, counter))) {
			factor.lastCounter = counter
			return nil
		}
	}
	return errMfaInvalid
}

func (s Sessions) BeginEnrollment(
	ctx context.Context,
	credentials Credentials,
) (string, []string, time.Time, error) {
	var secret string
	codes := make([]string, 10)
	var expires time.Time
	err := s.Work(ctx, func(ctx context.Context, tx SessionsStore) error {
		pending, _, err := s.pendingMFA(ctx, credentials, tx)
		if err != nil {
			return err
		}
		if pending.Attempts >= 5 {
			return errMfaInvalid
		}
		exists, err := tx.HasFactor(ctx, pending.AccountID)
		if err != nil {
			return err
		}
		if exists || pending.EncryptedSecret != nil {
			return errEnrollmentConflict
		}
		var seed [20]byte
		s.Keys.Random(seed[:])
		secret = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(seed[:])
		digests := make([][]byte, len(codes))
		for i := range codes {
			var proof [18]byte
			s.Keys.Random(proof[:])
			codes[i] = base64.RawURLEncoding.EncodeToString(proof[:])
			digests[i] = s.recoveryDigest(pending.AccountID, codes[i])
		}
		encrypted := s.Keys.Seal(pending.AccountID, seed[:])
		expires = pending.ExpiresAt
		err = tx.StageFactor(ctx, pending.ID, encrypted, digests)
		return err
	})
	return secret, codes, expires, err
}

func (s Sessions) VerifySecondFactor(
	ctx context.Context,
	credentials Credentials,
	recovery string,
	code string,
) (Principal, error) {
	var principal Principal
	err := s.Work(ctx, func(ctx context.Context, tx SessionsStore) error {
		pending, roles, err := s.pendingMFA(ctx, credentials, tx)
		if errors.Is(err, errAuthRequired) {
			return errMfaInvalid
		}
		if err != nil {
			return err
		}
		if pending.Attempts >= 5 {
			return errMfaInvalid
		}
		if err := tx.Proofs().ReserveFactor(ctx, pending.AccountID, pending.ID); err != nil {
			return err
		}
		if err := tx.CountFactorAttempt(ctx, pending.ID); err != nil {
			return err
		}
		factor, err := readFactor(ctx, tx, pending.AccountID)
		enrolling := errors.Is(err, value.ErrMissing)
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
			err = tx.InsertFactor(ctx, pending.AccountID, factor.secret, factor.lastCounter, factor.recovery)
		} else {
			err = saveFactorProof(ctx, tx, pending.AccountID, factor)
		}
		if err != nil {
			return err
		}
		if err := tx.ClearPending(ctx, pending.ID); err != nil {
			return err
		}
		principal = Principal{
			AccountID: pending.AccountID, Roles: roles, Token: s.Keys.Token(), ExpiresAt: s.Now().UTC().Add(sessionTTL),
		}
		createSessionValue, err := tx.CreateSession(ctx, principal.AccountID, staffTokenHash(principal.Token), principal.ExpiresAt)
		principal.ID = createSessionValue
		if err != nil {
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
	return principal, err
}

func (s Sessions) RefreshStepUp(
	ctx context.Context,
	credentials Credentials,
	body map[string]string,
) (time.Time, error) {
	var expires time.Time
	err := s.Work(ctx, func(ctx context.Context, tx SessionsStore) error {
		principal, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if err := tx.Proofs().ReserveFactor(ctx, principal.AccountID, principal.ID); err != nil {
			return err
		}
		factor, err := readFactor(ctx, tx, principal.AccountID)
		if errors.Is(err, value.ErrMissing) {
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
		expires = s.Now().UTC().Add(stepUpTTL)
		if expires.After(principal.ExpiresAt) {
			expires = principal.ExpiresAt
		}
		if err := tx.RefreshStepUp(ctx, principal.ID, expires); err != nil {
			return err
		}
		return insertAudit(ctx, tx, auditEntry{
			ActorID: principal.AccountID, TargetID: principal.ID, Action: "step_up", TargetType: "staff_session",
		})
	})
	return expires, err
}
