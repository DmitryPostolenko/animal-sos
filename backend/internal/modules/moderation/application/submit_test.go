package application

import (
	"context"
	"errors"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type reportFixture struct {
	Repository
	calls   string
	saved   Request
	limited bool
}

func (f *reportFixture) Discover(context.Context, value.ID, Command) (Target, error) {
	f.calls += "discover "
	return Target{Peer: value.ID{Valid: true}}, nil
}
func (f *reportFixture) LockPair(context.Context, value.ID, value.ID) error {
	f.calls += "pair "
	return nil
}
func (f *reportFixture) LockCase(context.Context, Target, value.ID) (value.ID, error) {
	f.calls += "case "
	return value.ID{Valid: true}, nil
}
func (f *reportFixture) CheckGrant(context.Context, Target, value.ID, Command) error {
	f.calls += "grant "
	return nil
}
func (f *reportFixture) LockDecision(context.Context, value.ID, value.ID) (value.ID, error) {
	f.calls += "decision "
	return value.ID{Valid: true}, nil
}
func (f *reportFixture) Previous(context.Context, Request) (value.ID, []byte, error) {
	f.calls += "prior "
	return value.ID{Valid: f.saved.Operation != ""}, f.saved.CommandDigest, nil
}
func (f *reportFixture) Receipt(context.Context, value.ID, Request) (Receipt, error) {
	f.calls += "read "
	return Receipt{Status: "accepted"}, nil
}
func (f *reportFixture) Limited(context.Context, value.ID) (bool, error) { return f.limited, nil }
func (f *reportFixture) Submit(_ context.Context, _ Request, region, _ value.ID) (Receipt, error) {
	if !region.Valid {
		return Receipt{}, ErrInvalid
	}
	f.calls += "submit "
	return Receipt{Status: "accepted"}, nil
}
func (f *reportFixture) Appeal(context.Context, Command, value.ID) (Receipt, error) {
	f.calls += "appeal "
	return Receipt{Status: "accepted"}, nil
}
func (f *reportFixture) Record(_ context.Context, in Request, _ value.ID) error {
	f.saved = in
	f.calls += "record "
	return nil
}

func TestReportSubmission(t *testing.T) {
	for _, op := range []string{"submit", "appeal"} {
		f := &reportFixture{}
		service := Reports{Work: func(ctx context.Context, _ identity.Credentials, apply func(context.Context, value.ID, Repository) error) error {
			return apply(ctx, value.ID{}, f)
		}}
		run := func(reason string) error {
			text := "explanation"
			_, err := service.Submit(t.Context(), identity.Credentials{}, op, "request", Command{TargetType: "case", Reason: reason, Explanation: &text})
			return err
		}
		want := "discover pair case grant prior "
		if op == "appeal" {
			want = "decision prior "
		}
		if err := run("other"); err != nil || f.calls != want+op+" record " {
			t.Fatal(err, f.calls)
		}
		f.calls = ""
		f.limited = true
		if err := run("other"); err != nil || f.calls != want+"read " {
			t.Fatal(err, f.calls)
		}
		if err := run("spam_or_fraud"); !errors.Is(err, ErrReused) {
			t.Fatal(err)
		}
		f.saved = Request{}
		if op == "submit" && !errors.Is(run("other"), ErrLimited) {
			t.Fatal("rate limit bypassed")
		}
	}
}
