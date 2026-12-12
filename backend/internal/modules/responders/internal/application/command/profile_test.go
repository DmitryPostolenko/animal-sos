package command

import (
	"context"
	"errors"
	"testing"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type profiles struct {
	state   *State
	body    []byte
	enabled bool
	calls   string
}

func (s *profiles) Account(context.Context, identity.Credentials) (value.ID, error) {
	return value.ID{Valid: true}, nil
}

func (s *profiles) Profile(context.Context, value.ID) (*application.Profile, error) {
	s.calls += "read "
	if s.state == nil {
		return nil, nil
	}
	return &application.Profile{VerificationStatus: s.state.Status}, nil
}

func (s *profiles) Previous(context.Context, value.ID, string, []byte) ([]byte, error) {
	return s.body, nil
}

func (s *profiles) Save(_ context.Context, _ value.ID, _ string, _, digest []byte) error {
	s.body = digest
	s.calls += "save "
	return nil
}

func (s *profiles) Lock(context.Context, value.ID) (*State, error) {
	s.calls += "lock "
	return s.state, nil
}

func (s *profiles) Area(context.Context, value.ID, geo.Point, int32) (bool, error) {
	s.calls += "area "
	return s.enabled, nil
}

func (s *profiles) Submit(context.Context, value.ID, Submission) error {
	s.calls += "submit "
	return nil
}

func (s *profiles) Update(context.Context, value.ID, Patch) error { s.calls += "patch "; return nil }
func (s *profiles) Enroll(context.Context, value.ID, Onboarding) error {
	s.calls += "enroll "
	return nil
}

func (s *profiles) Intent(context.Context, value.ID, string) error { s.calls += "intent "; return nil }
func (s *profiles) service() Profiles {
	return Profiles{Work: func(ctx context.Context, fn func(context.Context, Store) error) error { return fn(ctx, s) }}
}

func TestEnrollmentAndReplay(t *testing.T) {
	s := &profiles{enabled: true}
	in := Onboarding{Intent: "both", RegionID: value.ID{Valid: true}, AreaCenter: &geo.Point{}, RadiusM: new(int32(1000)), Availability: new("available")}
	run := func() (application.Profile, error) {
		s.calls = ""
		return s.service().Onboard(t.Context(), identity.Credentials{}, "same", in)
	}
	if _, err := run(); err != nil || s.calls != "lock area enroll intent save read " {
		t.Fatalf("onboarding %s %v", s.calls, err)
	}
	s.state = &State{Status: "suspended"}
	if profile, err := run(); err != nil || s.calls != "read " || profile.VerificationStatus != "suspended" {
		t.Fatal("replay used stale access or repeated enrollment")
	}
	in.Intent = "offer_help"
	if _, err := run(); !errors.Is(err, application.ErrReused) || s.calls != "" {
		t.Fatal("key reuse mutated state")
	}
	s.body = nil
	if _, err := run(); !errors.Is(err, application.ErrConflict) || s.calls != "lock " {
		t.Fatal("onboarding overwrote an existing area")
	}
}

func TestProfileChanges(t *testing.T) {
	s := &profiles{}
	ctx, c := t.Context(), identity.Credentials{}
	region := value.ID{Valid: true}
	in := Submission{RegionID: region, AreaCenter: &geo.Point{}, RadiusM: 2000, Capabilities: []string{"transport"}}
	submit := func() error { s.calls = ""; _, err := s.service().Apply(ctx, c, "apply", in); return err }
	if err := submit(); !errors.Is(err, application.ErrArea) || s.calls != "lock area " {
		t.Fatal("outside application persisted")
	}
	s.enabled = true
	if err := submit(); err != nil || s.calls != "lock area submit save read " {
		t.Fatal("missing submission")
	}
	if err := submit(); err != nil || s.calls != "read " {
		t.Fatal("application replay wrote twice")
	}
	s.body = nil
	s.state = &State{Region: region, Ordinary: true, Status: "suspended"}
	if err := submit(); !errors.Is(err, application.ErrConflict) {
		t.Fatal("resubmitted while suspended")
	}
	patch := func() error {
		s.calls = ""
		_, err := s.service().Patch(ctx, c, "patch", Patch{AreaCenter: in.AreaCenter, RadiusM: &in.RadiusM})
		return err
	}
	if err := patch(); !errors.Is(err, application.ErrConflict) || s.calls != "lock " {
		t.Fatal("suspended profile updated")
	}
	s.state.Status = "approved"
	if err := patch(); err != nil || s.calls != "lock area patch save read " {
		t.Fatal("area proposal not checked")
	}
	if err := patch(); err != nil || s.calls != "read " {
		t.Fatal("proposal repeated")
	}
}
