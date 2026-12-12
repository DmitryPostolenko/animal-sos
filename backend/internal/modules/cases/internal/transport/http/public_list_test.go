package transport

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

func TestPublicCaseQueryCanonicalizesEquivalentFilters(t *testing.T) {
	first, limit, cursor, valid := parsePublicCaseQuery("near=-0,8.5e1&radius_m=0500&animal_type=dog&region_id=AAAAAAAA-0000-0000-0000-000000000000")
	if !valid || limit != contract.DefaultPageSize || cursor != "" || first.Center != (geo.Point{Lat: 85, Lon: 0}) || first.RadiusM != 500 {
		t.Fatalf("unexpected parsed search: %+v, limit=%d, cursor=%q, valid=%t", first, limit, cursor, valid)
	}
	second, limit, cursor, valid := parsePublicCaseQuery("region_id=aaaaaaaa-0000-0000-0000-000000000000&animal_type=dog&near=0.0,85&radius_m=500&limit=100&cursor=opaque")
	if !valid || limit != 100 || cursor != "opaque" {
		t.Fatalf("unexpected parsed page: limit=%d, cursor=%q, valid=%t", limit, cursor, valid)
	}
	firstScope, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	secondScope, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstScope) != string(secondScope) {
		t.Fatalf("equivalent filters would produce different cursor scopes: %s and %s", firstScope, secondScope)
	}
}

func TestPublicCaseQueryRejectsUnsupportedInput(t *testing.T) {
	invalid := []string{
		"exact_position=true", "status=open&st%61tus=accepted", "status=completed", "animal_type=horse",
		"situation=", "region_id=unknown", "limit=0", "limit=101", "cursor=", "cursor=" + strings.Repeat("x", 1025),
		"near=10,20", "radius_m=100", "near=10,20&radius_m=0", "near=10,20&radius_m=50001",
		"bbox=10,20,11,21&near=10,20&radius_m=100", "bbox=170,0,-170,1", "bbox=0,0,1,0",
		"bbox=0,0,1", "bbox=0,0,1,1,1", "bbox=0,0,1,Infinity", "bbox=0,0,1,1%20", "bbox=0,0,0x1p0,1",
		"near=90,100&radius_m=500", "near=181,0&radius_m=500", "near=0,NaN&radius_m=500", "near=%zz,1&radius_m=500",
	}
	for _, raw := range invalid {
		if _, _, _, valid := parsePublicCaseQuery(raw); valid {
			t.Errorf("accepted params %q", raw)
		}
	}
}

func TestPublicBoundingBoxAreaUsesSurfaceArea(t *testing.T) {
	for _, tc := range []struct {
		bounds [4]float64
		tooBig bool
	}{
		{bounds: [4]float64{0, 0, 0.5, 0.5}},
		{bounds: [4]float64{0, 0, 1, 1}, tooBig: true},
		{bounds: [4]float64{0, 60, 1, 61}},
		{bounds: [4]float64{-180, -90, 180, 90}, tooBig: true},
	} {
		if area := query.BBoxArea(tc.bounds); (area > query.MaxAreaM2) != tc.tooBig {
			t.Errorf("bbox %v has unexpected area %.0f square meters", tc.bounds, area)
		}
	}
}
