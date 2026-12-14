package query

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type SpatialReader interface {
	Resolve(context.Context, contract.Point, value.ID) (value.ID, error)
	Project(context.Context, value.ID, contract.Point) (*contract.Point, error)
	WithinRadius(context.Context, value.ID, contract.Point, contract.Point, int32) (bool, error)
	CoversArea(context.Context, value.ID, contract.Point, int32) (bool, error)
}

type Coverage struct{ Reader SpatialReader }

func (s Coverage) Region(ctx context.Context, p contract.Point, region value.ID) (value.ID, error) {
	if !p.Valid() {
		return value.ID{}, contract.ErrOutsideCoverage
	}
	id, err := s.Reader.Resolve(ctx, p, region)
	if err == nil && !id.Valid {
		return value.ID{}, contract.ErrOutsideCoverage
	}
	return id, err
}

func (s Coverage) PublicPoint(ctx context.Context, region value.ID, p contract.Point, sensitive bool) (*contract.Point, error) {
	if sensitive || !p.Valid() {
		return nil, nil
	}
	return s.Reader.Project(ctx, region, p)
}

func (s Coverage) Within(ctx context.Context, id value.ID, center, candidate contract.Point, radius int) (bool, error) {
	if !center.Valid() || !candidate.Valid() || !domain.ValidRadius(radius) {
		return false, nil
	}
	return s.Reader.WithinRadius(ctx, id, center, candidate, int32(radius))
}

func (s Coverage) ValidArea(ctx context.Context, id value.ID, p contract.Point, radius int32) (bool, error) {
	if !id.Valid || !p.Valid() || !domain.ValidRadius(int(radius)) {
		return false, nil
	}
	return s.Reader.CoversArea(ctx, id, p, radius)
}
