package query

import (
	"context"
	"errors"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type directory struct {
	region value.ID
	scope  string
	count  int
}

func (r *directory) Decode(scope, token string) (value.ID, bool) {
	return value.ID{}, token == "" || token == r.scope && scope == r.scope
}

func (r *directory) Encode(scope string, id value.ID) *string {
	if id != r.region {
		return nil
	}
	r.scope = scope
	return &scope
}

func (r *directory) Regions(_ context.Context, _ value.ID, n int) ([]Region, error) {
	r.count = n
	return []Region{{ID: r.region}, {}}, nil
}

func (r *directory) Exists(_ context.Context, id value.ID) (bool, error) { return id == r.region, nil }
func (r *directory) Contacts(_ context.Context, region, _ value.ID, category, capability string, n int) ([]Contact, error) {
	if region != r.region || category != "transport" || capability != "transport" {
		return nil, errors.New("dropped filter")
	}
	r.count = n
	return []Contact{{ID: r.region}, {}}, nil
}

func TestDirectoryCursors(t *testing.T) {
	ctx := t.Context()
	id := value.ID{Valid: true}
	r := &directory{region: id}
	s := Directory{RegionReader: r, ContactReader: r, Cursor: r}
	page, err := s.Regions(ctx, 1, "")
	if err != nil || len(page.Items) != 1 || page.NextCursor == nil || r.count != 2 {
		t.Fatal("wrong region boundary")
	}
	if _, err = s.Contacts(ctx, id, "transport", "transport", 1, *page.NextCursor); !errors.Is(err, ErrInvalid) {
		t.Fatal("region cursor accepted for contacts")
	}
	list, err := s.Contacts(ctx, id, "transport", "transport", 1, "")
	if err != nil || len(list.Items) != 1 || list.NextCursor == nil || r.count != 2 {
		t.Fatal("wrong contact boundary")
	}
	if _, err = s.Contacts(ctx, id, "operator", "transport", 1, *list.NextCursor); !errors.Is(err, ErrInvalid) {
		t.Fatal("cursor crossed filters")
	}
	r.region = value.ID{}
	if _, err = s.Contacts(ctx, id, "transport", "transport", 1, ""); !errors.Is(err, contract.ErrOutsideCoverage) {
		t.Fatal("unknown region listed contacts")
	}
}
