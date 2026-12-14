package command

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type regionStore struct {
	calls []string
	write RegionWrite
	valid bool
	err   error
}

func (s *regionStore) ValidateGeometry(_ context.Context, geometry string) (bool, error) {
	s.calls = append(s.calls, "validate")
	if geometry == "" {
		panic("empty geometry")
	}
	return s.valid, s.err
}

func (s *regionStore) CreateRegion(_ context.Context, p RegionWrite) (contract.StaffRegion, error) {
	s.calls = append(s.calls, "create")
	s.write = p
	return contract.StaffRegion{Name: *p.Name}, nil
}

func (s *regionStore) UpdateRegion(_ context.Context, p RegionWrite) (contract.StaffRegion, error) {
	s.calls = append(s.calls, "update")
	s.write = p
	return contract.StaffRegion{ID: p.ID, Enabled: *p.Enabled}, nil
}

func TestSaveRegion(t *testing.T) {
	valid := contract.Polygon{{{Lat: 1, Lon: 2}, {Lat: 1, Lon: 3}, {Lat: 2, Lon: 2}, {Lat: 1, Lon: 2}}}
	malformed := contract.Polygon{}
	id := value.ParseID("12345678-1234-4234-8234-123456789abc")
	name, enabled := "Region", false
	failed := errors.New("storage unavailable")

	for _, tc := range []struct {
		name         string
		change       contract.RegionChange
		valid        bool
		storageError error
		wantErr      error
		calls        []string
	}{
		{name: "create", change: contract.RegionChange{Name: &name, Polygon: &valid}, valid: true, calls: []string{"validate", "create"}},
		{name: "disable without replacing boundary", change: contract.RegionChange{ID: id, Enabled: &enabled}, calls: []string{"update"}},
		{name: "reject malformed boundary before storage", change: contract.RegionChange{Polygon: &malformed}, wantErr: contract.ErrInvalidRegionGeometry},
		{name: "reject invalid topology before write", change: contract.RegionChange{Polygon: &valid}, wantErr: contract.ErrInvalidRegionGeometry, calls: []string{"validate"}},
		{name: "propagate validation outage", change: contract.RegionChange{Polygon: &valid}, storageError: failed, wantErr: failed, calls: []string{"validate"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &regionStore{valid: tc.valid, err: tc.storageError}
			got, err := (RegionChanges{Store: store}).Save(t.Context(), tc.change)
			if !errors.Is(err, tc.wantErr) || !slices.Equal(store.calls, tc.calls) {
				t.Fatalf("calls = %v, error = %v; want %v, %v", store.calls, err, tc.calls, tc.wantErr)
			}
			if err != nil {
				return
			}
			if tc.change.ID.Valid && (got.ID != tc.change.ID || got.Enabled || store.write.Enabled == nil || store.write.Geometry != nil) {
				t.Fatalf("disable lost patch semantics: result %+v, write %+v", got, store.write)
			}
			if !tc.change.ID.Valid && (got.Name != name || store.write.Geometry == nil) {
				t.Fatalf("create did not forward name and validated geometry: result %+v, write %+v", got, store.write)
			}
		})
	}
}
