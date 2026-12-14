package contract

import (
	"math"
	"regexp"
	"slices"
)

// Point uses stable names and field order in persisted replay digests.
// HTTP request parsing is deliberately separate from this shared value.
type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

func (p Point) Valid() bool {
	return !math.IsNaN(p.Lat) && !math.IsNaN(p.Lon) &&
		p.Lat >= -90 && p.Lat <= 90 && p.Lon >= -180 && p.Lon <= 180
}

type Polygon [][]Point

// ValidShape enforces the pilot limits and coordinate rules. Spatial
// topology, including hole placement and self-intersections, needs PostGIS.
func (p Polygon) ValidShape() bool {
	if len(p) < 1 || len(p) > 16 {
		return false
	}
	points := 0
	for _, ring := range p {
		points += len(ring)
		if points > 8000 || len(ring) < 4 || len(ring) > 2000 || ring[0] != ring[len(ring)-1] {
			return false
		}
		for j, point := range ring {
			if !point.Valid() || (j > 0 && math.Abs(point.Lon-ring[j-1].Lon) > 180) {
				return false
			}
		}
	}
	return true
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
