package postgres

import (
	"encoding/json"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

type geoJSONPolygon struct {
	Type        string         `json:"type"`
	Coordinates [][][2]float64 `json:"coordinates"`
}

// EncodePolygon converts an accepted ring shape to PostGIS longitude-first order.
func EncodePolygon(p contract.Polygon) (string, error) {
	geometry := geoJSONPolygon{Type: "Polygon", Coordinates: make([][][2]float64, len(p))}
	for i, ring := range p {
		geometry.Coordinates[i] = make([][2]float64, len(ring))
		for j, point := range ring {
			geometry.Coordinates[i][j] = [2]float64{point.Lon, point.Lat}
		}
	}
	data, err := json.Marshal(geometry)
	return string(data), err
}

// DecodePolygon restores named points for both public and staff reads.
func DecodePolygon(raw []byte) (contract.Polygon, error) {
	var geometry geoJSONPolygon
	if err := json.Unmarshal(raw, &geometry); err != nil {
		return nil, err
	}
	if geometry.Type != "Polygon" {
		return nil, errors.New("invalid region geometry")
	}
	polygon := make(contract.Polygon, len(geometry.Coordinates))
	for i, ring := range geometry.Coordinates {
		polygon[i] = make([]contract.Point, len(ring))
		for j, coordinate := range ring {
			polygon[i][j] = contract.Point{Lat: coordinate[1], Lon: coordinate[0]}
		}
	}
	return polygon, nil
}
