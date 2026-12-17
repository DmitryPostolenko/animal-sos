package application

import (
	"context"
	"testing"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type authDesk struct {
	desk
	attempts           int16
	secret             []byte
	enrolled           bool
	challenge, revoked bool
	last               int64
}

func (d *authDesk) CheckBootstrap(context.Context) (bool, error)           { return d.enrolled, nil }
func (d *authDesk) FindOwner(context.Context, string) (value.ID, error)    { return testID(1), nil }
func (d *authDesk) GrantOwner(context.Context, value.ID) (value.ID, error) { return testID(4), nil }
func (d *authDesk) RecordBootstrap(context.Context) error                  { d.enrolled = true; return nil }

func TestOwnerBootstrap(t *testing.T) {
	d := &authDesk{}
	s := Bootstrap{Work: inMemory[BootstrapStore](d)}
	if err := s.Grant(t.Context(), "staff@example.test"); err != nil || d.actions() != "grant_role" {
		t.Fatal(err, d.actions())
	}
	if err := s.Grant(t.Context(), "staff@example.test"); err != ErrBootstrapAlreadyRun {
		t.Fatal(err)
	}
}

func (d *authDesk) Proofs() identity.StaffProofs { return d }
func (d *authDesk) Verify(context.Context, value.ID, string, string) (string, error) {
	return "staff@example.test", nil
}

func (d *authDesk) ReserveFactor(context.Context, value.ID, value.ID) error { return nil }
func (d *authDesk) Token() string                                           { return "test" }
func (d *authDesk) Random([]byte)                                           {}
func (d *authDesk) TOTP([]byte, int64) string                               { return "valid" }
func (d *authDesk) Seal(_ value.ID, b []byte) []byte                        { return b }
func (d *authDesk) Open(_ value.ID, b []byte) ([]byte, error)               { return b, nil }
func (d *authDesk) StartChallenge(context.Context, []byte, value.ID, time.Time) error {
	d.challenge = true
	return nil
}

func (d *authDesk) LockChallenge(context.Context, []byte, value.ID) (value.ID, error) {
	return testID(4), nil
}

func (d *authDesk) ChallengeAccount(context.Context, string) (value.ID, error) { return testID(1), nil }
func (d *authDesk) HasActiveFactor(context.Context, value.ID) (bool, error)    { return d.enrolled, nil }
func (d *authDesk) AdvanceChallenge(context.Context, value.ID, []byte, value.ID, time.Time) (int64, error) {
	return 1, nil
}

func (d *authDesk) PendingAccount(context.Context, []byte) (value.ID, error) { return testID(1), nil }
func (d *authDesk) LockPending(context.Context, []byte, value.ID) (LockPendingResult, error) {
	return LockPendingResult{ID: testID(4), Attempts: d.attempts, EncryptedSecret: d.secret}, nil
}

func (d *authDesk) HasFactor(context.Context, value.ID) (bool, error) { return d.enrolled, nil }
func (d *authDesk) StageFactor(_ context.Context, _ value.ID, secret []byte, _ [][]byte) error {
	d.secret = secret
	return nil
}

func (d *authDesk) CountFactorAttempt(context.Context, value.ID) error { d.attempts++; return nil }
func (d *authDesk) LockFactor(context.Context, value.ID) (LockFactorResult, error) {
	if !d.enrolled {
		return LockFactorResult{}, value.ErrMissing
	}
	return LockFactorResult{Secret: d.secret, LastCounter: d.last}, nil
}

func (d *authDesk) InsertFactor(_ context.Context, _ value.ID, _ []byte, last int64, _ [][]byte) error {
	d.enrolled = true
	d.last = last
	return nil
}

func (d *authDesk) ClearPending(context.Context, value.ID) error { return nil }
func (d *authDesk) CreateSession(context.Context, value.ID, []byte, time.Time) (value.ID, error) {
	return testID(3), nil
}

func (d *authDesk) RecordFactorProof(_ context.Context, _ value.ID, last int64, _ [][]byte) error {
	d.last = last
	return nil
}

func (d *authDesk) RefreshStepUp(context.Context, value.ID, time.Time) error { return nil }
func (d *authDesk) RevokeSession(context.Context, value.ID) error            { d.revoked = true; return nil }

func TestStaffSessions(t *testing.T) {
	ctx := t.Context()
	c := signedIn()
	d := &authDesk{}
	now := time.Unix(300, 0)
	s := Sessions{Access: testAccess(), Keys: d, Now: func() time.Time { return now }, Work: inMemory[SessionsStore](d), Start: func(context.Context, string, string, string) (identity.EmailChallenge, error) {
		return identity.EmailChallenge{ID: testID(4).String()}, nil
	}}
	if _, _, err := s.Challenge(ctx, "", "", ""); err != nil || !d.challenge {
		t.Fatal(err)
	}
	if state, _, _, err := s.AdvanceEmailChallenge(ctx, "", "test", testID(4), nil); err != nil || state != "enrollment_required" {
		t.Fatal(err, state)
	}
	if _, codes, _, err := s.BeginEnrollment(ctx, c); err != nil || len(codes) != 10 {
		t.Fatal(err)
	}
	if _, err := s.VerifySecondFactor(ctx, c, "", "invalid"); err != errMfaInvalid || d.attempts != 1 || d.enrolled {
		t.Fatal(err, d.attempts)
	}
	if user, err := s.VerifySecondFactor(ctx, c, "", "valid"); err != nil || user.AccountID != testID(1) || !d.enrolled {
		t.Fatal(err)
	}
	if p, err := s.CurrentPrincipal(ctx, c); err != nil || p.ID != testID(3) {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if expires, err := s.RefreshStepUp(ctx, c, map[string]string{"code": "valid"}); err != nil || !expires.Equal(time.Unix(500, 0)) || !expires.Before(now.Add(stepUpTTL)) {
		t.Fatal(err)
	}
	if err := s.EndSession(ctx, Credentials{Session: "test"}); err != ErrCSRFInvalid || d.revoked {
		t.Fatal(err)
	}
	if err := s.EndSession(ctx, c); err != nil || !d.revoked || d.actions() != "mfa_enroll,sign_in,step_up,sign_out" {
		t.Fatal(err, d.actions())
	}
}
