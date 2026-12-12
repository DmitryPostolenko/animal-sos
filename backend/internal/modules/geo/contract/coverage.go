package contract

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

func (p Point) Valid() bool { return p.Lat >= -90 && p.Lat <= 90 && p.Lon >= -180 && p.Lon <= 180 }

var ErrOutsideCoverage = errors.New("outside enabled service coverage")

type Coverage interface {
	Region(context.Context, Point, value.ID) (value.ID, error)
	PublicPoint(context.Context, value.ID, Point, bool) (*Point, error)
}
