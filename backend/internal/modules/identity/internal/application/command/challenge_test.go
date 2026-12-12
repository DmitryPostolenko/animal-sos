package command

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type deliveryLog struct {
	*proofsStore
	saved                Challenge
	committed, disabled  bool
	failCommit, failSend bool
	sent                 int
}

func (r *deliveryLog) Enabled() bool { return !r.disabled }
func (r *deliveryLog) Send(_ context.Context, email, code, _ string) error {
	if !r.committed || r.saved.Email != email || !bytes.Equal(r.saved.CodeDigest, digest("otp", r.saved.ID.Bytes[:], []byte(code))) {
		return outage
	}
	r.sent++
	if r.failSend {
		return outage
	}
	return nil
}

func (r *deliveryLog) Address(context.Context, value.ID) (string, string, error) {
	return "current@example.invalid", "en", nil
}
func (r *deliveryLog) WebRecipient(context.Context, string) (value.ID, error) { return value.ID{}, nil }

func (r *deliveryLog) Invalidate(_ context.Context, _ []byte, purpose string, _ time.Time) error {
	r.purpose = purpose
	return nil
}

func (r *deliveryLog) SaveChallenge(_ context.Context, c Challenge) error {
	if r.purpose != c.Purpose {
		return outage
	}
	r.saved = c
	return nil
}

func (r *deliveryLog) transaction(ctx context.Context, run func(context.Context, ChallengeStore) error) error {
	r.committed = false
	if err := run(ctx, r); err != nil {
		return err
	}
	if r.failCommit {
		return outage
	}
	r.committed = true
	return nil
}

func TestSendChallenge(t *testing.T) {
	ctx := t.Context()
	r := &deliveryLog{proofsStore: newProof("")}
	use := Send{Proofs: proofs(), Work: r.transaction, Mailer: r, NewID: func() value.ID { return challengeID }, NewCode: func() (string, error) { return "pass", nil }}
	send := func(want error) {
		t.Helper()
		c, err := use.Mobile(ctx, " Demo@Example.Invalid ", "en", "ip", device)
		if err != want || err != nil && c.ID != "" || err == nil && c.ID != challengeID.String() {
			t.Fatal("mail result", err)
		}
	}
	r.disabled = true
	send(contract.ErrUnavailable)
	r.disabled = false
	r.failCommit = true
	send(outage)
	if r.sent != 0 {
		t.Fatal("mail sent before commit")
	}
	r.failCommit, r.failSend = false, true
	send(outage)
	if !r.committed || r.sent != 1 {
		t.Fatal("lost SMTP response removed the send reservation")
	}
	r.failSend = false
	send(nil)
	if r.saved.Email != "demo@example.invalid" || r.purpose != mobile || r.saved.ExpiresAt.Sub(at) != 10*time.Minute {
		t.Fatal("mobile delivery")
	}
	if _, err := use.Staff(ctx, "bad", "en", "ip"); err != contract.ErrInvalid {
		t.Fatal(err)
	}
	if _, err := use.Staff(ctx, r.saved.Email, "en", "ip"); err != nil || r.purpose != staff {
		t.Fatal(err)
	}
	in := contract.Erasure{IP: "ip"}
	if _, err := use.Deletion(ctx, in, r.saved.Email, "en"); err != nil || r.saved.Account.Valid || r.purpose != deletionWeb {
		t.Fatal("unbound proof", err)
	}
	in.Mobile, in.Credentials = true, credentials
	if _, err := use.Deletion(ctx, in, "unused@example.invalid", "en"); err != nil || r.saved.Account != owner || r.purpose != deletionMobile || r.saved.Email != "current@example.invalid" {
		t.Fatal("bound proof", err)
	}
}

func TestRateReservation(t *testing.T) {
	ctx := t.Context()
	r := newProof(mobile)
	r.window = at.Add(-time.Hour + 12*time.Second)
	r.resend = at.Add(12100 * time.Millisecond)
	p := proofs()
	_, err := p.sending(ctx, r, digest("send"), "ip", device)
	var failure *contract.Failure
	if !errors.As(err, &failure) || failure.RetryAfter != 13 || !slices.IsSorted(r.locks) || len(r.events) != 0 {
		t.Fatal("retry should round the longest wait up")
	}
	r.rateErr = outage
	if err = p.verification(ctx, r, "ip", device); err != outage || len(r.events) != 0 {
		t.Fatal("rate lookup failed open")
	}
}
