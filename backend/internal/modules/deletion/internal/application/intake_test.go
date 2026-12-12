package application

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type intakeFixture struct {
	IntakeStore
	record domain.Record
	calls  string
}

func (f *intakeFixture) LockAccount(context.Context, value.ID) (string, error) { return "active", nil }
func (f *intakeFixture) Receipt(context.Context, value.ID, value.ID) (Receipt, error) {
	return Receipt{}, nil
}

func (f *intakeFixture) Cases(context.Context, value.ID) ([]Case, error) {
	return []Case{{Assigned: true, Region: value.ID{Valid: true}, Messages: true}}, nil
}

func (f *intakeFixture) LockCase(_ context.Context, id value.ID) (Case, error) {
	return Case{ID: id, Authored: true, Open: true}, nil
}

func (f *intakeFixture) ActiveAssignment(context.Context, value.ID) (value.ID, error) {
	return value.ID{Valid: true}, nil
}

func (f *intakeFixture) Revoke(context.Context, value.ID, value.ID, value.ID, time.Time) error {
	f.calls += "revoke "
	return nil
}

func (f *intakeFixture) UpdateRevision(context.Context, value.ID) error {
	f.calls += "revision "
	return nil
}

func (f *intakeFixture) DisableAccount(context.Context, value.ID) error {
	f.calls += "disable "
	return nil
}

func (f *intakeFixture) HideCase(context.Context, value.ID, time.Time, bool) error {
	f.calls += "hide "
	return nil
}

func (f *intakeFixture) TrackMedia(context.Context, value.ID, value.ID, value.ID) error {
	f.calls += "media "
	return nil
}

func (f *intakeFixture) Find(value.ID) (domain.Record, bool, error) {
	return f.record, f.record.ID.Valid, nil
}

func (f *intakeFixture) Now(context.Context) (time.Time, error) {
	f.calls += "clock "
	return time.Unix(123, 456789), nil
}

func (f *intakeFixture) Create(context.Context, value.ID, value.ID, value.ID, Receipt) error {
	f.calls += "create "
	return nil
}

func (f *intakeFixture) Record(context.Context, domain.Record) error {
	f.calls += "record "
	return nil
}

func (f *intakeFixture) Write(r domain.Record) error { f.calls += "write"; f.record = r; return nil }

func TestDeletionIntake(t *testing.T) {
	ctx := t.Context()
	f := &intakeFixture{}
	intake := Intake{Store: f, Journal: f}
	target := value.ID{Valid: true}
	a, err := intake.StartAccount(ctx, target)
	if err != nil || a.CleanupDueAt.Sub(a.RequestedAt) != 30*24*time.Hour || f.calls != "clock create revoke revision disable media record write" {
		t.Fatal(err, f.calls)
	}
	f.calls = ""
	b, err := intake.StartAccount(ctx, target)
	if err != nil || !reflect.DeepEqual(a, b) || strings.Contains(f.calls, "clock") {
		t.Fatal("intent changed", err)
	}
	f.record = domain.Record{}
	f.calls = ""
	if err := intake.StartCase(ctx, target, value.ID{}); err != nil || f.calls != "clock create revoke hide media record write" {
		t.Fatal(err, f.calls)
	}
}

func TestProofBeforeDeletion(t *testing.T) {
	f := &intakeFixture{}
	var denial error = identity.ErrChallenge
	verify := func(context.Context, identity.Erasure, value.ID, string) (value.ID, error) {
		return value.ID{Valid: true}, denial
	}
	c := Confirmation{Work: func(ctx context.Context, apply func(context.Context, identity.VerifyDeletion, contract.Erasure) error) error {
		return apply(ctx, verify, Intake{Store: f, Journal: f})
	}}
	for _, mobile := range []bool{false, true} {
		in := identity.Erasure{Mobile: mobile}
		f.calls = ""
		denial = identity.ErrChallenge
		if _, err := c.Confirm(t.Context(), in, value.ID{}, ""); err != denial || f.calls != "" {
			t.Fatal(err, f.calls)
		}
		denial = nil
		if out, err := c.Confirm(t.Context(), in, value.ID{}, ""); err != nil || !out.ID.Valid {
			t.Fatal(err)
		}
	}
}
