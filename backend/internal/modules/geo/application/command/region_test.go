package command

import (
	"context"
	"errors"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type regionStore struct {
	call  string
	write contract.RegionChange
	err   error
}

func (s *regionStore) CreateRegion(_ context.Context, p contract.RegionChange) (contract.StaffRegion, error) {
	s.call, s.write = "create", p
	return contract.StaffRegion{}, s.err
}

func (s *regionStore) UpdateRegion(_ context.Context, p contract.RegionChange) (contract.StaffRegion, error) {
	s.call, s.write = "update", p
	return contract.StaffRegion{ID: p.ID}, s.err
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
		storageError error
		wantErr      error
		call         string
	}{
		{name: "create", change: contract.RegionChange{Name: &name, Polygon: &valid}, call: "create"},
		{name: "replace boundary", change: contract.RegionChange{ID: id, Polygon: &valid}, call: "update"},
		{name: "disable without replacing boundary", change: contract.RegionChange{ID: id, Enabled: &enabled}, call: "update"},
		{name: "reject malformed boundary before storage", change: contract.RegionChange{Polygon: &malformed}, wantErr: contract.ErrInvalidRegionGeometry},
		{name: "propagate invalid topology", change: contract.RegionChange{Polygon: &valid}, storageError: contract.ErrInvalidRegionGeometry, wantErr: contract.ErrInvalidRegionGeometry, call: "create"},
		{name: "propagate outage", change: contract.RegionChange{ID: id, Polygon: &valid}, storageError: failed, wantErr: failed, call: "update"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &regionStore{err: tc.storageError}
			got, err := (RegionChanges{Store: store}).Save(t.Context(), tc.change)
			if !errors.Is(err, tc.wantErr) || store.call != tc.call {
				t.Fatalf("call = %q, error = %v; want %q, %v", store.call, err, tc.call, tc.wantErr)
			}
			if store.call != "" && store.write != tc.change {
				t.Fatal("typed change or omitted fields were not preserved")
			}
			if err == nil && got.ID != tc.change.ID {
				t.Fatal("lost region identity")
			}
		})
	}
}
