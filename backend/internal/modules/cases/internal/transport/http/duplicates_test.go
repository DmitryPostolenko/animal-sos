package transport

import (
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/infrastructure/cryptoimpl"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func TestDuplicateSearchBindsCursorToNormalizedFilters(t *testing.T) {
	first, limit, cursor, valid := parseDuplicateSearch("animal_type=dog&near=-0,8.5e1")
	if !valid || limit != contract.DefaultPageSize || cursor != "" || first.Center != (geo.Point{Lat: 85, Lon: 0}) {
		t.Fatalf("unexpected first page filter: %+v, limit=%d, cursor=%q, valid=%t", first, limit, cursor, valid)
	}
	s, err := cryptoimpl.NewCursor(cryptoimpl.Digests([32]byte{})("case-cursor-key-v1", nil))
	if err != nil {
		t.Fatal(err)
	}
	in := query.Distance{ID: value.ParseID("10000000-0000-0000-0000-000000000000"), DistanceM: 123.45}
	token := s.Encode(first.Scope(), in)
	second, limit, cursor, valid := parseDuplicateSearch("near=0.0,85&animal_type=dog&limit=2&cursor=" + token)
	if !valid || limit != 2 || cursor != token {
		t.Fatalf("unexpected next page filter: %+v, limit=%d, cursor=%q, valid=%t", second, limit, cursor, valid)
	}
	var out query.Distance
	if !s.Decode(second.Scope(), cursor, &out) || out != in {
		t.Fatal("cursor did not preserve position with an equivalent filter")
	}
	for _, raw := range []string{"animal_type=cat&near=0,85", "animal_type=dog&near=1,85", "animal_type=dog&near=0,84"} {
		filter, _, _, valid := parseDuplicateSearch(raw)
		if !valid || s.Decode(filter.Scope(), token, &out) {
			t.Errorf("cursor was not bound to the original filters for params %q", raw)
		}
	}
}

func TestDuplicateSearchRejectsInvalidQueries(t *testing.T) {
	for _, raw := range []string{
		"", "animal_type=dog", "near=1,2", "animal_type=DOG&near=1,2",
		"animal_type=dog&near=1,2&animal%5Ftype=cat", "animal_type=dog&near=1,2&n%65ar=1,2",
		"animal_type=dog&near=1,2&radius_m=300", "animal_type=dog&near=1,2&limit=0",
		"animal_type=dog&near=1,2&cursor=" + strings.Repeat("x", maxCursorLength+1),
		"animal_type=dog&near=181,0", "animal_type=dog&near=0,91", "animal_type=dog&near=NaN,1",
		"animal_type=dog&near=1,2,3", "animal_type=dog&near=1,%ZZ",
	} {
		if _, _, _, valid := parseDuplicateSearch(raw); valid {
			t.Errorf("accepted invalid params %q", raw)
		}
	}
}
