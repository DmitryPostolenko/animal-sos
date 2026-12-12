package command

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type rotations struct {
	accounts
	parent   Parent
	used     bool
	consumed int
	replay   *Replay
	binding  Binding
	pair     SessionPair
	fail     error
}

func (r *rotations) RefreshOwner(context.Context, []byte) (value.ID, error) { return owner, nil }
func (r *rotations) LockRefresh(context.Context, []byte) (Parent, error) {
	r.steps = append(r.steps, "family")
	return r.parent, nil
}

func (r *rotations) KeyUsed(context.Context, value.ID, []byte, time.Time) (bool, error) {
	return r.used, nil
}
func (r *rotations) Consume(_ context.Context, _ value.ID, attempt []byte, _ time.Time) error {
	r.consumed++
	r.parent.Grant.Consumed = true
	r.parent.Grant.AttemptDigest = attempt
	return nil
}

func (r *rotations) SaveReplay(_ context.Context, b Binding, data []byte, expires time.Time) error {
	if b.Family != family || b.Parent != challengeID || b.Child != device || !expires.Equal(at.Add(time.Minute)) {
		return outage
	}
	r.replay = &Replay{Child: b.Child, Ciphertext: data}
	return r.fail
}

func (r *rotations) Replay(context.Context, value.ID, time.Time) (*Replay, error) {
	return r.replay, nil
}

func (r *rotations) Seal(p SessionPair, b Binding) ([]byte, error) {
	r.pair, r.binding = p, b
	return []byte("sealed"), nil
}

func (r *rotations) Open(data []byte, b Binding) (SessionPair, error) {
	if string(data) != "sealed" || !reflect.DeepEqual(r.binding, b) {
		return SessionPair{}, outage
	}
	return r.pair, nil
}

func TestRefreshRotation(t *testing.T) {
	ctx := t.Context()
	r := &rotations{parent: Parent{Family: family, ID: challengeID, Grant: domain.Refresh{ExpiresAt: at.Add(time.Hour)}}}
	use := Refresh{Work: work[RotationStore](r), Token: token, Digest: digest, Now: clock, Cipher: r}
	run := func(key string, want error) SessionPair {
		t.Helper()
		pair, err := use.Execute(ctx, "parent", key)
		if err != want || err != nil && pair != (SessionPair{}) {
			t.Fatal("unexpected rotation result", err)
		}
		return pair
	}
	r.status = "suspended"
	run("a", contract.ErrRefresh)
	if !slices.Equal(r.steps, []string{"account"}) {
		t.Fatal("read family before active account")
	}
	r.status = "active"
	r.used = true
	run("a", contract.ErrKeyUsed)
	if r.consumed != 0 || !slices.Equal(r.steps[1:], []string{"account", "family"}) {
		t.Fatal("key reuse consumed the token")
	}
	r.used = false
	first := run("a", nil)
	if first.AccessToken == "" || !first.AccessExpiresAt.Equal(at.Add(15*time.Minute)) || first != run("a", nil) || r.consumed != 1 {
		t.Fatal("same attempt did not replay")
	}
	r.replay = nil
	run("a", contract.ErrRefresh)
	if r.revoked.Valid {
		t.Fatal("missing replay revoked the family")
	}
	run("b", contract.ErrRefresh)
	if r.revoked != family {
		t.Fatal("different attempt did not revoke family")
	}
	r.parent.Grant.Consumed = false
	r.fail = outage
	run("c", outage)
}
