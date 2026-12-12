package command

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func proofs() Proofs {
	return Proofs{Digest: digest, Now: clock, Limits: Limits{IPSendsPerHour: 5, DeviceSendsPerHour: 4, IPVerificationsPerHour: 6, DeviceVerificationsPerHour: 7}}
}

type proofsStore struct {
	accounts
	locks              []int64
	resend, window     time.Time
	events             [][]byte
	purpose            string
	proof              StoredProof
	attempts, consumed int
	rateErr            error
}

func (r *proofsStore) LockScope(_ context.Context, id int64) error {
	r.locks = append(r.locks, id)
	return nil
}

func (r *proofsStore) WindowStart(context.Context, []byte, time.Time, int32) (time.Time, error) {
	return r.window, r.rateErr
}
func (r *proofsStore) ResendAt(context.Context, []byte) (time.Time, error) { return r.resend, nil }
func (r *proofsStore) AddEvent(_ context.Context, key []byte, _ time.Time) error {
	r.events = append(r.events, key)
	return nil
}

func (r *proofsStore) LockChallenge(_ context.Context, id value.ID, purpose string) (*StoredProof, error) {
	if r.purpose != purpose || id != challengeID {
		return nil, nil
	}
	return &r.proof, nil
}

func (r *proofsStore) CountFailure(context.Context, value.ID) error {
	r.attempts++
	r.proof.Proof.Attempts++
	return nil
}

func (r *proofsStore) ConsumeChallenge(context.Context, value.ID, time.Time) error {
	r.proof.Proof.Consumed = true
	r.consumed++
	return nil
}

func (r *proofsStore) FindOrCreate(context.Context, string, string) (application.Account, error) {
	return application.Account{ID: owner, Status: r.status}, nil
}

func (r *proofsStore) CreateFamily(_ context.Context, a, d value.ID) (value.ID, error) {
	if a != owner || d != device {
		return value.ID{}, outage
	}
	r.steps = append(r.steps, "family")
	return family, nil
}

func newProof(purpose string) *proofsStore {
	return &proofsStore{accounts: accounts{status: "active"}, purpose: purpose,
		proof: StoredProof{Email: "test@example.invalid", Locale: "en", Proof: domain.Proof{
			ExpiresAt: at.Add(time.Minute), Digest: digest("otp", challengeID.Bytes[:], []byte("pass")),
		}}}
}

func TestLogin(t *testing.T) {
	r := newProof(mobile)
	use := Verify{Proofs: proofs(), Token: token, Versions: versions, Work: work[LoginStore](r)}
	in := Login{ID: challengeID, DeviceID: device, Code: "wrong", TermsVersion: versions.Terms, PrivacyVersion: versions.Privacy}
	run := func(want error) {
		t.Helper()
		pair, err := use.Execute(t.Context(), in, "ip")
		if err != want || err != nil && pair != (SessionPair{}) || err == nil && pair.AccessToken == "" {
			t.Fatal("unexpected login result", err)
		}
	}
	run(contract.ErrChallenge)
	if r.attempts != 1 || len(r.events) != 2 || !slices.IsSorted(r.locks) {
		t.Fatal("attempt reservation")
	}
	in.Code = "pass"
	in.TermsVersion = "old"
	run(contract.ErrDocuments)
	if r.consumed != 0 {
		t.Fatal("policy mismatch consumed proof")
	}
	in.TermsVersion = versions.Terms
	run(nil)
	if r.consumed != 1 || !slices.Equal(r.steps, []string{"documents", "family"}) || r.session.Family != family {
		t.Fatal("incomplete login")
	}
	run(contract.ErrChallenge)
	r = newProof(mobile)
	r.status = "suspended"
	use.Work = work[LoginStore](r)
	run(contract.ErrChallenge)
	if r.consumed != 1 || r.session.Family.Valid {
		t.Fatal("disabled account received a grant")
	}
	r = newProof(mobile)
	use.Work = func(ctx context.Context, run func(context.Context, LoginStore) error) error {
		if err := run(ctx, r); err != nil {
			return err
		}
		return outage
	}
	run(outage)
}

func TestStaffProofs(t *testing.T) {
	ctx := t.Context()
	r := newProof(staff)
	use := Staff{Store: r, Proofs: proofs()}
	if err := use.ReserveFactor(ctx, owner, family); err != nil || len(r.events) != 2 || !slices.IsSorted(r.locks) {
		t.Fatal(err)
	}
	r.window = at.Add(-time.Hour + time.Second)
	if err := use.ReserveFactor(ctx, owner, family); err == nil || len(r.events) != 2 {
		t.Fatal("rate limit not enforced")
	}
	r.window = time.Time{}
	r.purpose = mobile
	if _, err := use.Verify(ctx, challengeID, "pass", "ip"); err != contract.ErrChallenge {
		t.Fatal(err)
	}
	r.purpose = staff
	addr, err := use.Verify(ctx, challengeID, "pass", "ip")
	if err != nil || addr != r.proof.Email || r.consumed != 1 {
		t.Fatal(err)
	}
	if _, err = use.Verify(ctx, challengeID, "pass", "ip"); err != contract.ErrChallenge {
		t.Fatal("consumed proof accepted")
	}
}

func (r *proofsStore) RateDevice(context.Context, []byte) (value.ID, error) { return device, nil }
func (r *proofsStore) ProofOwner(_ context.Context, _ value.ID, purpose string, expected value.ID) (value.ID, error) {
	if purpose == deletionWeb && !expected.Valid || purpose == deletionMobile && expected == owner {
		return owner, nil
	}
	return value.ID{}, outage
}

func TestErasureProof(t *testing.T) {
	for _, purpose := range []string{deletionWeb, deletionMobile} {
		r := newProof(purpose)
		use := Deletion{Proofs: proofs(), Store: r}
		in := contract.Erasure{Mobile: purpose == deletionMobile, IP: "ip"}
		if in.Mobile {
			if _, err := use.Verify(t.Context(), in, challengeID, "pass"); err != contract.ErrRequired || len(r.events) > 0 {
				t.Fatal(err)
			}
			in.Credentials = credentials
		}
		if _, err := use.Verify(t.Context(), in, challengeID, "wrong"); err != contract.ErrChallenge || r.attempts != 1 {
			t.Fatal(err)
		}
		id, err := use.Verify(t.Context(), in, challengeID, "pass")
		if err != nil || id != owner || r.consumed != 1 {
			t.Fatal(err)
		}
		if in.Mobile && !bytes.Equal(r.events[1], digest("verify-device", device.Bytes[:])) {
			t.Fatal("wrong verification device")
		}
	}
}
