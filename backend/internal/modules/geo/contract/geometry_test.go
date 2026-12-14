package contract

import (
	"encoding/json"
	"math"
	"testing"
)

func TestGeometryValuesDoNotOwnCodecs(t *testing.T) {
	if _, ok := any(&Point{}).(json.Unmarshaler); ok {
		t.Fatal("request parsing belongs to HTTP, not the shared point")
	}
	if _, ok := any(Polygon{}).(interface{ GeoJSON() (string, error) }); ok {
		t.Fatal("database encoding belongs to the PostgreSQL adapter")
	}
}

func TestRegionBoundaryShape(t *testing.T) {
	// Deliberately coincident points: shape checks are not topology checks.
	rings := func(count, size int) Polygon {
		p := make(Polygon, count)
		for i := range p {
			p[i] = make([]Point, size)
		}
		return p
	}
	for _, test := range []struct {
		name    string
		polygon Polygon
		valid   bool
	}{
		{"no rings", nil, false},
		{"empty ring", Polygon{nil}, false},
		{"too short", rings(1, 3), false},
		{"open", Polygon{{{}, {Lon: 1}, {Lat: 1}, {Lat: 2}}}, false},
		{"invalid point", Polygon{{{}, {Lat: 91}, {}, {}}}, false},
		{"non-finite", Polygon{{{}, {Lon: math.NaN()}, {}, {}}}, false},
		{"dateline crossing", Polygon{{{Lon: -100}, {Lon: 81}, {}, {Lon: -100}}}, false},
		{"dateline limit", Polygon{{{Lon: -100}, {Lon: 80}, {}, {Lon: -100}}}, true},
		{"maximum rings", rings(16, 4), true},
		{"too many rings", rings(17, 4), false},
		{"long ring", rings(1, 2001), false},
		{"maximum points", rings(4, 2000), true},
		{"too many points", append(rings(4, 2000), make([]Point, 4)), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.polygon.ValidShape() != test.valid {
				t.Fatalf("shape acceptance should be %t", test.valid)
			}
		})
	}
}
