package geo

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo/internal/domain"
)

type Point = domain.Point
type Polygon = domain.Polygon
type Interval = domain.Interval
type Hours = domain.Hours
type Bounds = domain.Bounds
type Result = domain.Result
type Geocoder = application.Geocoder

func PolygonFromGeoJSON(raw []byte) (Polygon, error) { return domain.PolygonFromGeoJSON(raw) }
func ValidLocale(value string) bool                  { return domain.ValidLocale(value) }
func ValidHours(hours Hours) bool                    { return domain.ValidHours(hours) }
func ValidContactCategory(value string) bool         { return domain.ValidContactCategory(value) }
func ValidCapability(value string) bool              { return domain.ValidCapability(value) }
