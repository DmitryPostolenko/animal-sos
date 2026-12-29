package command

import (
	"bytes"
	"context"
	"errors"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type registry struct {
	user     identity.Session
	calls    string
	affected bool
	reply    string
}

func (r *registry) Account(context.Context, identity.Credentials) (value.ID, error) {
	return r.user.Account, nil
}
func (r *registry) Installation(context.Context, identity.Credentials) (identity.Session, error) {
	return r.user, nil
}
func (r *registry) Lock(context.Context, []byte) error   { r.calls += "lock "; return nil }
func (r *registry) Expire(context.Context, []byte) error { r.calls += "expire "; return nil }
func (r *registry) Register(_ context.Context, s identity.Session, _, _ string, cipher, digest []byte) (Binding, error) {
	if s != r.user || !bytes.Equal(cipher, []byte{1}) || !bytes.Equal(digest, []byte{2}) {
		return Binding{}, errors.New("scope mismatch")
	}
	r.calls += "register "
	return Binding{DeviceID: s.Device}, nil
}
func (r *registry) Disable(_ context.Context, actor, id value.ID) (bool, error) {
	return r.affected && actor == r.user.Account && id.Valid, nil
}
func (r *registry) MarkRead(_ context.Context, actor, id value.ID) (bool, error) {
	return r.affected && actor == r.user.Account && id.Valid, nil
}
func (r *registry) RecordReply(_ context.Context, actor, id value.ID, reply string) (string, error) {
	r.calls += "reply "
	if !r.affected || actor != r.user.Account || !id.Valid {
		return "", nil
	}
	if r.reply == "" {
		r.reply = reply
	}
	return r.reply, nil
}

func TestOutreachReply(t *testing.T) {
	r := &registry{}
	s := Inbox{Work: func(ctx context.Context, fn func(context.Context, InboxStore) error) error { return fn(ctx, r) }}
	id := value.ID{Valid: true, Bytes: [16]byte{1}}
	run := func(reply string) error { return s.Reply(t.Context(), identity.Credentials{}, id, reply) }
	if err := run("need_help"); !errors.Is(err, identity.ErrRequired) || r.calls != "" {
		t.Fatal("anonymous reply reached the store")
	}
	r.user.Account = value.ID{Valid: true, Bytes: [16]byte{2}}
	for _, invalid := range []string{"", "STILL_ACTIVE", "need_help ", "other"} {
		if err := run(invalid); !errors.Is(err, application.ErrInvalid) || r.calls != "" {
			t.Fatal("unsupported reply reached the store")
		}
	}
	if err := run("need_help"); !errors.Is(err, application.ErrMissing) {
		t.Fatal("missing recipient was accepted")
	}
	r.affected = true
	for range 2 {
		if err := run("need_help"); err != nil {
			t.Fatal("first reply or identical retry failed")
		}
	}
	if err := run("still_active"); !errors.Is(err, application.ErrReplied) || r.reply != "need_help" {
		t.Fatal("conflicting retry replaced the recorded reply")
	}
	r.affected = false
	if err := run("need_help"); !errors.Is(err, application.ErrMissing) {
		t.Fatal("replay disclosed an expired grant")
	}
}

func TestDevices(t *testing.T) {
	ctx, c := t.Context(), identity.Credentials{}
	id := value.ID{Valid: true}
	r := &registry{user: identity.Session{Account: id, Family: id, Device: id}}
	s := Devices{Work: func(ctx context.Context, fn func(context.Context, DeviceStore) error) error { return fn(ctx, r) },
		Seal: func(actor, device value.ID, _ string) ([]byte, []byte) {
			if actor != r.user.Account || device != r.user.Device {
				t.Fatal("wrong token binding")
			}
			r.calls += "seal "
			return []byte{1}, []byte{2}
		}}
	if _, err := s.Bind(ctx, c, Registration{DeviceID: value.ID{Valid: true, Bytes: [16]byte{1}}}); !errors.Is(err, application.ErrInstallation) || r.calls != "" {
		t.Fatal("foreign device reached token handling")
	}
	out, err := s.Bind(ctx, c, Registration{DeviceID: id})
	if err != nil || out.State != "active" || out.DeviceID != id || r.calls != "seal lock expire register " {
		t.Fatal("device registered without scoped lock")
	}
	if err := s.Unbind(ctx, c, id); !errors.Is(err, application.ErrMissing) {
		t.Fatal("unknown device disabled")
	}
	r.affected = true
	if err := s.Unbind(ctx, c, id); err != nil {
		t.Fatal(err)
	}
}

func TestMarkRead(t *testing.T) {
	r := &registry{user: identity.Session{Account: value.ID{Valid: true}}}
	s := Inbox{Work: func(ctx context.Context, fn func(context.Context, InboxStore) error) error { return fn(ctx, r) }}
	run := func() error { return s.MarkRead(t.Context(), identity.Credentials{}, value.ID{Valid: true}) }
	if err := run(); !errors.Is(err, application.ErrMissing) {
		t.Fatal("unowned notice marked")
	}
	r.affected = true
	if err := run(); err != nil {
		t.Fatal(err)
	}
	r.user.Account.Valid = false
	if err := run(); !errors.Is(err, identity.ErrRequired) {
		t.Fatal("anonymous read acknowledged")
	}
}
