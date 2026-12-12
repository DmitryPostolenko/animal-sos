package command

import (
	"context"
	"errors"
	"testing"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type reviews struct {
	calls                    string
	actor, applicant, review value.ID
}

func (r *reviews) Apply(_ context.Context, id value.ID, in contract.Decision, clear bool) (contract.Review, error) {
	if in.Actor != r.actor || id != r.applicant || clear != (in.Selected != nil) || in.Approved == nil {
		return contract.Review{}, errors.New("incorrect decision")
	}
	r.calls += "write "
	return contract.Review{ID: r.review, ReviewerID: r.actor}, nil
}

func (r *reviews) Lookup(_ context.Context, id, applicant, actor value.ID) (contract.Review, error) {
	if id != r.review || applicant != r.applicant || actor != r.actor {
		return contract.Review{}, errors.New("scope")
	}
	r.calls += "lookup "
	return contract.Review{ID: id, ReviewerID: actor}, nil
}

func (r *reviews) Notice(_ context.Context, id value.ID, review contract.Review) error {
	if id != r.applicant || review.ID != r.review {
		return errors.New("wrong notice")
	}
	r.calls += "notice "
	return nil
}

func TestVerification(t *testing.T) {
	id := func(b byte) value.ID { return value.ID{Valid: true, Bytes: [16]byte{b}} }
	r := &reviews{actor: id(1), applicant: id(2), review: id(3)}
	var revokeErr error
	s := Verification{Reviews: r, Area: func(_ context.Context, region value.ID, _ geo.Point, radius int32) (bool, error) {
		r.calls += "area "
		return region == id(4) && radius == 2000, nil
	},
		Revoke: func(_ context.Context, applicant, actor value.ID) error {
			if applicant != r.applicant || actor != r.actor {
				t.Fatal("wrong case scope")
			}
			r.calls += "revoke "
			return revokeErr
		}}
	app := contract.Applicant{ID: r.applicant, Region: id(4), Status: "pending_review", Requested: []string{"transport"}, ProposalID: id(5), Proposal: &contract.Area{Radius: 2000}}
	in := contract.Decision{Actor: r.actor, Outcome: "approved", Approved: app.Requested, Selected: new("stale")}
	ctx := t.Context()
	run := func() (contract.Review, error) { r.calls = ""; return s.Decide(ctx, app, in) }
	if _, err := run(); !errors.Is(err, contract.ErrArea) || r.calls != "" {
		t.Fatal("stale approval")
	}
	in.Selected = new(app.ProposalID.String())
	if got, err := run(); err != nil || got.ID != r.review || r.calls != "area write revoke notice " {
		t.Fatalf("approval %q %v", r.calls, err)
	}
	r.calls = ""
	if got, err := s.Lookup(ctx, r.review, r.applicant, r.actor); err != nil || got.ID != r.review || r.calls != "lookup " {
		t.Fatal("replay has side effects")
	}
	if _, err := s.Lookup(ctx, r.review, r.applicant, id(6)); err == nil {
		t.Fatal("cross-actor receipt")
	}
	app.Status = "approved"
	in = contract.Decision{Actor: r.actor, Outcome: "suspended"}
	revokeErr = errors.New("handoff failed")
	if got, err := run(); !errors.Is(err, revokeErr) || got.ID.Valid || r.calls != "write revoke " {
		t.Fatal("revocation failure did not abort review")
	}
	revokeErr = nil
	if _, err := run(); err != nil || r.calls != "write revoke notice " {
		t.Fatal("suspension skipped handoff")
	}
	in.Actor = app.ID
	if _, err := run(); !errors.Is(err, contract.ErrTransition) || r.calls != "" {
		t.Fatal("self review allowed")
	}
}
