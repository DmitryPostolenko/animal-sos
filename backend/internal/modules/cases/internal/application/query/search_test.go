package query

import (
	"context"
	"errors"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
)

type index struct {
	matches []Match
	capM    int32
	calls   int
}

func (i *index) Recent(context.Context, Filter, SearchPosition, int) ([]Match, error) {
	return i.matches, nil
}
func (i *index) Spatial(context.Context, Filter, int) ([]Match, error) {
	i.calls++
	return i.matches, nil
}
func (i *index) RadiusCap(context.Context, Filter) (int32, error) { return i.capM, nil }

func pair() []Match {
	return []Match{
		{PublicCase: model.PublicCase{ID: caseID, UpdatedAt: now}, DistanceM: 30, RadiusCap: 100},
		{PublicCase: model.PublicCase{ID: newerID, UpdatedAt: now}, DistanceM: 30, RadiusCap: 100},
	}
}

func TestPublicSearch(t *testing.T) {
	ctx := t.Context()
	i := &index{matches: pair(), capM: 100}
	s := Search{Reader: i, Cursor: &cursor{}}
	page, err := s.List(ctx, Filter{}, 1, "")
	if err != nil || page.NextCursor == nil || page.Items[0].ID != caseID {
		t.Fatal(err)
	}
	if _, err = s.List(ctx, Filter{AnimalType: "dog"}, 1, *page.NextCursor); !errors.Is(err, contract.ErrInvalid) {
		t.Fatal("filter changed", err)
	}
	if _, err = s.List(ctx, Filter{BBox: &[4]float64{-50, -50, 50, 50}}, 1, ""); !errors.Is(err, contract.ErrZoomIn) || i.calls != 0 {
		t.Fatal("area", err)
	}
	i.matches = make([]Match, contract.PublicViewportMaxItems+1)
	if _, err = s.List(ctx, Filter{BBox: &[4]float64{0, 0, 0.01, 0.01}}, 1, ""); !errors.Is(err, contract.ErrZoomIn) || i.calls != 1 {
		t.Fatal("count", err)
	}
}

func TestRadiusSnapshot(t *testing.T) {
	ctx := t.Context()
	i := &index{matches: pair(), capM: 99}
	s := Search{Cursor: &cursor{}, Snapshot: func(ctx context.Context, run func(context.Context, SearchReader) error) error { return run(ctx, i) }}
	f := Filter{RadiusM: 100}
	if _, err := s.List(ctx, f, 1, ""); !errors.Is(err, contract.ErrZoomIn) || i.calls != 0 {
		t.Fatal("center cap", err)
	}
	i.capM = 100
	i.matches[1].RadiusCap = 99
	if _, err := s.List(ctx, f, 1, ""); !errors.Is(err, contract.ErrZoomIn) {
		t.Fatal("second region cap", err)
	}
	i.matches = pair()
	page, err := s.List(ctx, f, 1, "")
	if err != nil || page.NextCursor == nil {
		t.Fatal(err)
	}
	page, err = s.List(ctx, f, 1, *page.NextCursor)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != newerID || page.NextCursor != nil {
		t.Fatal("equal distance position", err)
	}
}

func TestPossibleDuplicates(t *testing.T) {
	ctx := t.Context()
	r := &views{matches: pair()}
	s := r.cases()
	f := DuplicateFilter{AnimalType: "dog"}
	if _, err := s.Duplicates(ctx, identity.Bearer([]string{"expired"}), f, 1, ""); !errors.Is(err, identity.ErrRequired) {
		t.Fatal(err)
	}
	page, err := s.Duplicates(ctx, creds, f, 1, "")
	if err != nil || page.NextCursor == nil {
		t.Fatal(err)
	}
	if _, err = s.Duplicates(ctx, creds, f, 1, *page.NextCursor); err != nil || r.distance.ID != caseID || r.distance.DistanceM != 30 {
		t.Fatal("position", err)
	}
	f.Center.Lat++
	if _, err = s.Duplicates(ctx, creds, f, 1, *page.NextCursor); !errors.Is(err, contract.ErrInvalid) {
		t.Fatal("position scope", err)
	}
}
