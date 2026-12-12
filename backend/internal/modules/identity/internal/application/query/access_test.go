package query

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type accounts struct {
	owner, device, family value.ID
	status                string
	profile               *application.Profile
	failure               error
	checked               bool
}

func (s *accounts) AccessOwner(context.Context, []byte) (value.ID, error) { return s.owner, s.failure }
func (s *accounts) LockAccount(context.Context, value.ID) (application.Account, error) {
	return application.Account{ID: s.owner, Status: s.status}, nil
}
func (s *accounts) CurrentFamily(context.Context, []byte, time.Time) (value.ID, error) {
	s.checked = true
	return s.family, nil
}
func (s *accounts) ActiveDevice(context.Context, value.ID, value.ID) (value.ID, error) {
	return s.device, nil
}
func (s *accounts) Profile(context.Context, []byte, time.Time) (*application.Profile, error) {
	return s.profile, s.failure
}

func clock() time.Time { return time.Unix(100, 0) }

func TestAccess(t *testing.T) {
	ctx := t.Context()
	c := contract.Bearer([]string{"Bearer " + strings.Repeat("x", 43)})
	r := &accounts{owner: value.ID{Valid: true}, status: "suspended"}
	use := Authenticate{Now: clock, Work: func(ctx context.Context, run func(context.Context, AccessReader) error) error { return run(ctx, r) }}
	if id, err := use.Execute(ctx, c); err != contract.ErrRequired || id.Valid || r.checked {
		t.Fatal("suspended account reached credential check")
	}
	r.status = "active"
	if id, err := use.Execute(ctx, c); err != contract.ErrRequired || id.Valid || !r.checked {
		t.Fatal("did not recheck after locking")
	}
	r.family = value.ID{Bytes: [16]byte{2}, Valid: true}
	if id, err := use.Execute(ctx, c); err != nil || id != r.owner {
		t.Fatal("active account", err)
	}
	access := Access{Reader: r, Now: clock}
	if _, err := access.Session(ctx, contract.Credentials{}); err != contract.ErrRequired {
		t.Fatal(err)
	}
	r.device = value.ID{Bytes: [16]byte{3}, Valid: true}
	grant, err := access.Installation(ctx, c)
	if err != nil || grant.Device != r.device || grant.Family != r.family || grant.Account != r.owner {
		t.Fatal("installation", err)
	}
	r.failure = errors.New("storage")
	if grant, err = access.Installation(ctx, c); err != r.failure || grant.Account.Valid {
		t.Fatal("failed lookup returned a grant")
	}
}

func TestProfile(t *testing.T) {
	r := &accounts{}
	use := Profile{Reader: r, Now: clock}
	if _, err := use.Read(t.Context(), "missing"); err != contract.ErrRequired {
		t.Fatal(err)
	}
	r.profile = &application.Profile{ID: "account", Roles: []string{"user"}}
	got, err := use.Read(t.Context(), "active")
	if err != nil || got.ID != r.profile.ID || !slices.Equal(got.Roles, []string{"user"}) {
		t.Fatal(err)
	}
	r.failure = errors.New("storage")
	if got, err = use.Read(t.Context(), "active"); err != r.failure || got.ID != "" {
		t.Fatal("failed read returned data")
	}
}
