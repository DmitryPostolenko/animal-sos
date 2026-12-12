package query

import (
	"context"
	"errors"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type reader struct {
	id      value.ID
	profile *application.Profile
}

func (r reader) Account(context.Context, identity.Credentials) (value.ID, error) { return r.id, nil }
func (r reader) Profile(context.Context, value.ID) (*application.Profile, error) {
	return r.profile, nil
}

func TestProfile(t *testing.T) {
	ctx := t.Context()
	r := reader{}
	var commitErr error
	service := Profile{Work: func(ctx context.Context, fn func(context.Context, application.Reader) error) error {
		if err := fn(ctx, r); err != nil {
			return err
		}
		return commitErr
	}}
	read := func() (application.Profile, error) { return service.Read(ctx, identity.Credentials{}) }
	if _, err := read(); !errors.Is(err, identity.ErrRequired) {
		t.Fatal("missing user authorized")
	}
	r.id.Valid = true
	p, err := read()
	if err != nil || p.ID != r.id || p.VerificationStatus != "not_applied" || p.Availability != "paused" || p.Preferences.NewCasePush == nil || *p.Preferences.NewCasePush || p.AnimalTypes == nil {
		t.Fatal("unsafe default")
	}
	r.profile = &application.Profile{ID: r.id, VerificationStatus: "suspended", OrdinaryAccess: true}
	if p, err = read(); err != nil || p.OrdinaryAccess {
		t.Fatal("suspended account retained access")
	}
	commitErr = errors.New("commit")
	if p, err = read(); !errors.Is(err, commitErr) || p.ID.Valid {
		t.Fatal("returned profile after failed commit")
	}
}
