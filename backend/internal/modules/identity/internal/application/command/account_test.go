package command

import (
	"context"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type profiles struct{ accounts }

func (s *profiles) RevokeAll(_ context.Context, id value.ID, _ time.Time) error {
	s.revoked = id
	return nil
}

func (s *profiles) UpdateProfile(_ context.Context, id value.ID, p application.ProfilePatch) (application.Profile, error) {
	return application.Profile{ID: id.String(), DisplayName: p.DisplayName}, nil
}

func TestAccountChanges(t *testing.T) {
	ctx := t.Context()
	r := &profiles{}
	use := Account{Work: work[AccountStore](r), Now: clock, Versions: versions}
	name := "Demo"
	patch := application.ProfilePatch{DisplayName: &name}
	if _, err := use.Update(ctx, "expired", patch); err != contract.ErrRequired {
		t.Fatal(err)
	}
	r.status = "active"
	p, err := use.Update(ctx, "active", patch)
	if err != nil || p.ID != owner.String() || p.DisplayName != &name {
		t.Fatal(err)
	}
	if err = use.Accept(ctx, contract.Credentials{}, "old", "old"); err != contract.ErrRequired {
		t.Fatal("checked documents before access", err)
	}
	if err = use.Accept(ctx, credentials, "old", versions.Privacy); err != contract.ErrDocuments {
		t.Fatal(err)
	}
	if err = use.Accept(ctx, credentials, versions.Terms, versions.Privacy); err != nil || r.steps[len(r.steps)-1] != "documents" {
		t.Fatal(err)
	}
	if err = use.Logout(ctx, "active", false); err != nil || r.revoked != family {
		t.Fatal("logout", err)
	}
	if err = use.Logout(ctx, "active", true); err != nil || r.revoked != owner {
		t.Fatal("logout-all", err)
	}
}
