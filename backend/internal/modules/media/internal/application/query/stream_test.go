package query

import (
	"context"
	"errors"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type grants struct {
	tx, revoked bool
	checks      int
	after       func()
}

func (g *grants) Session(context.Context, identity.Credentials) (identity.Session, error) {
	id := value.ID{Valid: true}
	return identity.Session{Account: id, Family: id}, nil
}

func (g *grants) Resolve(context.Context, value.ID, value.ID) (application.Derivative, error) {
	g.checks++
	return application.Derivative{State: "ready", Stream: !g.revoked, Preview: "preview/demo"}, nil
}

func (g *grants) Rendition(context.Context, value.ID, value.ID, value.ID) (string, error) {
	return "preview", nil
}

func (g *grants) Read(_ context.Context, key string, limit int64) ([]byte, error) {
	if g.tx || key != "preview/demo" || limit != 256<<10 {
		return nil, errors.New("wrong stream read")
	}
	g.after()
	return []byte{1}, nil
}

func TestStreamRecheck(t *testing.T) {
	g := &grants{after: func() {}}
	s := Stream{Objects: g, Work: func(ctx context.Context, fn func(context.Context, Grants) error) error {
		g.tx = true
		defer func() { g.tx = false }()
		return fn(ctx, g)
	}}
	read := func() ([]byte, error) { return s.Read(t.Context(), identity.Credentials{}, value.ID{Valid: true}) }
	if data, err := read(); err != nil || len(data) != 1 || g.checks != 2 {
		t.Fatal("stream skipped permission checks")
	}
	g.after = func() { g.revoked = true }
	if data, err := read(); !errors.Is(err, application.ErrMissing) || data != nil || g.checks != 4 {
		t.Fatal("grant revoked during read, bytes escaped")
	}
	if data, err := read(); !errors.Is(err, application.ErrMissing) || data != nil || g.checks != 5 {
		t.Fatal("already revoked stream reached storage")
	}
}
