package contract

import (
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
)

type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

func (p Point) Valid() bool {
	return !math.IsNaN(p.Lat) && !math.IsNaN(p.Lon) &&
		p.Lat >= -90 && p.Lat <= 90 && p.Lon >= -180 && p.Lon <= 180
}

func (p *Point) UnmarshalJSON(raw []byte) error {
	fields, err := ObjectFields(raw, "lat", "lon")
	if err != nil || len(fields) != 2 ||
		json.Unmarshal(fields["lat"], &p.Lat) != nil ||
		json.Unmarshal(fields["lon"], &p.Lon) != nil {
		return ErrInvalidObject
	}
	if !p.Valid() {
		return errors.New("point out of range")
	}
	return nil
}

type Polygon [][]Point

type geoJSONPolygon struct {
	Type        string         `json:"type"`
	Coordinates [][][2]float64 `json:"coordinates"`
}

// GeoJSON validates ring shape and uses longitude-first order for PostGIS.
// PostGIS validates topology, including holes and self-intersections.
func (p Polygon) GeoJSON() (string, error) {
	if len(p) < 1 || len(p) > 16 {
		return "", errors.New("invalid ring count")
	}
	geometry := geoJSONPolygon{Type: "Polygon", Coordinates: make([][][2]float64, len(p))}
	points := 0
	for i, ring := range p {
		points += len(ring)
		if points > 8000 {
			return "", errors.New("too many polygon points")
		}
		if len(ring) < 4 || len(ring) > 2000 || ring[0] != ring[len(ring)-1] {
			return "", errors.New("invalid or open ring")
		}
		geometry.Coordinates[i] = make([][2]float64, len(ring))
		for j, point := range ring {
			if !point.Valid() || (j > 0 && math.Abs(point.Lon-ring[j-1].Lon) > 180) {
				return "", errors.New("unsupported pilot polygon")
			}
			geometry.Coordinates[i][j] = [2]float64{point.Lon, point.Lat}
		}
	}
	data, err := json.Marshal(geometry)
	return string(data), err
}

func PolygonFromGeoJSON(raw []byte) (Polygon, error) {
	var geometry geoJSONPolygon
	if err := json.Unmarshal(raw, &geometry); err != nil {
		return nil, err
	}
	if geometry.Type != "Polygon" {
		return nil, errors.New("invalid region geometry")
	}
	polygon := make(Polygon, len(geometry.Coordinates))
	for i, ring := range geometry.Coordinates {
		polygon[i] = make([]Point, len(ring))
		for j, coordinate := range ring {
			polygon[i][j] = Point{Lat: coordinate[1], Lon: coordinate[0]}
		}
	}
	return polygon, nil
}

type Interval struct {
	DayOfWeek int    `json:"day_of_week"`
	OpensAt   string `json:"opens_at"`
	ClosesAt  string `json:"closes_at"`
}

type Hours []Interval

var (
	timePattern   = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	localePattern = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)
)

func ValidLocale(value string) bool {
	return len(value) <= 35 && localePattern.MatchString(value)
}

func ValidHours(hours Hours) bool {
	if hours == nil || len(hours) > 28 {
		return false
	}
	for i, interval := range hours {
		if interval.DayOfWeek < 1 || interval.DayOfWeek > 7 ||
			!timePattern.MatchString(interval.OpensAt) ||
			(interval.ClosesAt != "24:00" && !timePattern.MatchString(interval.ClosesAt)) ||
			interval.OpensAt >= interval.ClosesAt {
			return false
		}
		for _, previous := range hours[:i] {
			if previous.DayOfWeek == interval.DayOfWeek &&
				previous.OpensAt < interval.ClosesAt && interval.OpensAt < previous.ClosesAt {
				return false
			}
		}
	}
	return true
}

func ValidContactCategory(value string) bool {
	return slices.Contains([]string{"animal_assistance", "transport", "wildlife", "veterinary_care", "operator"}, value)
}

func ValidCapability(value string) bool {
	return slices.Contains([]string{"basic_assistance", "transport", "wildlife_handling", "veterinary_care"}, value)
}
