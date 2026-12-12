package contract

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var ErrOutsideCoverage = errors.New("outside enabled service coverage")

type Coverage interface {
	Region(context.Context, Point, value.ID) (value.ID, error)
	PublicPoint(context.Context, value.ID, Point, bool) (*Point, error)
}

type AreaCheck func(context.Context, value.ID, Point, int32) (bool, error)

type Spatial interface {
	Coverage
	Within(context.Context, value.ID, Point, Point, int) (bool, error)
	ValidArea(context.Context, value.ID, Point, int32) (bool, error)
}

type EnabledRegions interface {
	ListEnabledRegionIDs(context.Context) ([]value.ID, error)
}
