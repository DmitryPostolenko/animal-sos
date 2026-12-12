package command

import (
	"context"
	"errors"
	"testing"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type grants struct {
	records
	item    application.Derivative
	granted bool
	deleted bool
}

func (r *grants) Resolve(context.Context, value.ID, value.ID) (application.Derivative, error) {
	return r.item, nil
}

func (r *grants) Grant(_ context.Context, p Grant) (bool, error) {
	if p.Family != id(7) || p.Assignment != r.item.Assignment || !p.Acknowledged {
		return false, errors.New("incorrect grant")
	}
	return r.granted, nil
}

func (r *grants) LockDeletion(context.Context, value.ID, value.ID) (string, error) {
	return r.item.State, nil
}

func (r *grants) Delete(context.Context, value.ID) error { r.deleted = true; return nil }

func TestOpen(t *testing.T) {
	r := &grants{item: application.Derivative{Warning: true, Stream: true, Assignment: id(4), Preview: "preview/demo"}}
	r.owner = id(1)
	now := time.Unix(123, 0)
	s := Open{Now: func() time.Time { return now }, Work: func(ctx context.Context, fn func(context.Context, Grants) error) error { return fn(ctx, r) }}
	open := func(ack bool) (Descriptor, error) {
		return s.Execute(t.Context(), identity.Credentials{}, id(2), "preview", ack)
	}
	if _, err := open(true); !errors.Is(err, application.ErrMediaNotReady) {
		t.Fatal("unprocessed media available")
	}
	r.item.State = "ready"
	if _, err := open(false); !errors.Is(err, application.ErrWarningRequired) {
		t.Fatal("warning bypassed")
	}
	if _, err := open(true); !errors.Is(err, application.ErrConflictingGrant) {
		t.Fatal("overwrote active choice")
	}
	r.granted = true
	if d, err := open(true); err != nil || d.Kind != "authorized_stream" || d.GetURL != "" || !d.Expires.Equal(now.Add(time.Minute)) {
		t.Fatal("wrong stream scope")
	}
	r.item.Stream = false
	s.Sign = func(_ context.Context, key string, _ time.Time) (string, error) { return key, nil }
	if d, err := open(true); err != nil || d.Kind != "signed_get" || d.GetURL != r.item.Preview {
		t.Fatal("wrong rendition")
	}
	r.item.Preview = "accepted/demo"
	if _, err := open(true); !errors.Is(err, application.ErrMissing) {
		t.Fatal("signed original")
	}
}

func TestRemove(t *testing.T) {
	r := &grants{}
	r.owner = id(1)
	s := Remove{Work: func(ctx context.Context, fn func(context.Context, Deletions) error) error { return fn(ctx, r) }}
	run := func() error { return s.Execute(t.Context(), identity.Credentials{}, id(2)) }
	if err := run(); !errors.Is(err, application.ErrReadOnly) || r.deleted {
		t.Fatal("read-only delete")
	}
	s.Enabled = true
	if err := run(); err != nil || !r.deleted {
		t.Fatal("delete not applied")
	}
	r.deleted = false
	r.item.State = "deleted"
	if err := run(); err != nil || r.deleted {
		t.Fatal("replayed delete repeated writes")
	}
}
