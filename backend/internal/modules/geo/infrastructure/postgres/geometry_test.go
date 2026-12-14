package postgres

import (
	"reflect"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

func TestPolygonGeoJSON(t *testing.T) {
	polygon := contract.Polygon{
		{{Lat: 1, Lon: 10}, {Lat: 5, Lon: 10}, {Lat: 5, Lon: 14}, {Lat: 1, Lon: 10}},
		{{Lat: 3, Lon: 11}, {Lat: 4, Lon: 11}, {Lat: 4, Lon: 12}, {Lat: 3, Lon: 11}},
	}
	const raw = `{"type":"Polygon","coordinates":[[[10,1],[10,5],[14,5],[10,1]],[[11,3],[11,4],[12,4],[11,3]]]}`
	if encoded, err := EncodePolygon(polygon); err != nil || encoded != raw {
		t.Fatal("PostGIS must receive longitude-first coordinates, including holes")
	}
	if decoded, err := DecodePolygon([]byte(raw)); err != nil || !reflect.DeepEqual(decoded, polygon) {
		t.Fatal("PostGIS polygon did not round-trip")
	}
	for _, bad := range []string{`{`, `{"type":"MultiPolygon","coordinates":[]}`, `{"type":"Polygon","coordinates":"invalid"}`} {
		if _, err := DecodePolygon([]byte(bad)); err == nil {
			t.Fatal("invalid stored polygon accepted")
		}
	}
}
