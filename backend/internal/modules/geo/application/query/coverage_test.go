package query

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type geography struct {
	id        value.ID
	projected *contract.Point
	calls     int
}

func (g *geography) Resolve(context.Context, contract.Point, value.ID) (value.ID, error) {
	return g.id, nil
}

func (g *geography) Project(context.Context, value.ID, contract.Point) (*contract.Point, error) {
	g.calls++
	return g.projected, nil
}

func (g *geography) WithinRadius(context.Context, value.ID, contract.Point, contract.Point, int32) (bool, error) {
	g.calls++
	return true, nil
}

func (g *geography) CoversArea(context.Context, value.ID, contract.Point, int32) (bool, error) {
	g.calls++
	return true, nil
}

func TestPublicArea(t *testing.T) {
	ctx := t.Context()
	id := value.ID{Valid: true}
	exact := contract.Point{Lat: 1}
	g := &geography{}
	s := Coverage{Reader: g}
	if _, err := s.Region(ctx, exact, id); !errors.Is(err, contract.ErrOutsideCoverage) {
		t.Fatal("missing region was accepted")
	}
	g.id = id
	if got, err := s.Region(ctx, exact, id); err != nil || got != id {
		t.Fatal("region not resolved")
	}
	if p, err := s.PublicPoint(ctx, id, exact, true); err != nil || p != nil || g.calls != 0 {
		t.Fatal("sensitive location sent to projection")
	}
	if p, err := s.PublicPoint(ctx, id, exact, false); err != nil || p != nil {
		t.Fatal("missing public point fell back to exact location")
	}
	g.projected = &contract.Point{Lat: 2}
	if p, err := s.PublicPoint(ctx, id, exact, false); err != nil || p == nil || *p != *g.projected {
		t.Fatal("public point not used")
	}
	g.calls = 0
	for _, radius := range []int{999, 1000, 50000, 50001} {
		want := radius == 1000 || radius == 50000
		if ok, err := s.Within(ctx, id, exact, exact, radius); err != nil || ok != want {
			t.Errorf("proximity radius %d", radius)
		}
		if ok, err := s.ValidArea(ctx, id, exact, int32(radius)); err != nil || ok != want {
			t.Errorf("review radius %d", radius)
		}
	}
	if g.calls != 4 {
		t.Fatal("invalid radius reached the adapter")
	}
}

type quota struct{ used int }

func (q *quota) Bounds(context.Context, value.ID) (*contract.Bounds, error) {
	return &contract.Bounds{}, nil
}

func (q *quota) TakeSlot(context.Context, value.ID) (bool, error) { q.used++; return q.used == 1, nil }

func TestLocationQuota(t *testing.T) {
	ctx := t.Context()
	id := value.ID{Valid: true}
	g := &geography{}
	q := &quota{}
	s := Locations{Coverage: Coverage{Reader: g}, Bounds: q, Quota: q, Timeout: time.Second}
	if _, err := s.Search(ctx, id, id, "demo", "en"); !errors.Is(err, ErrUnavailable) || q.used != 0 {
		t.Fatal("reserved capacity without a provider")
	}
	s.Provider = suggestions{{ProviderRef: "demo", Label: "Demo"}}
	if _, err := s.Reverse(ctx, id, id, contract.Point{}, "en"); !errors.Is(err, contract.ErrOutsideCoverage) || q.used != 0 {
		t.Fatal("outside point reached provider")
	}
	g.id = id
	if list, err := s.Search(ctx, id, id, "demo", "en"); err != nil || len(list) != 1 || q.used != 1 {
		t.Fatalf("allowed search failed: %v", err)
	}
	if r, err := s.Reverse(ctx, id, id, contract.Point{}, "en"); !errors.Is(err, ErrRateLimited) || r != nil {
		t.Fatal("reverse bypassed shared quota")
	}
	q.used = 0
	if r, err := s.Reverse(ctx, id, id, contract.Point{}, "en"); err != nil || r == nil {
		t.Fatal("allowed reverse failed")
	}
}
