package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/publicconfig/internal/domain"
)

type Regions[T any] interface {
	ListEnabledRegionIDs(context.Context) ([]T, error)
}

func Load[T any](ctx context.Context, source Regions[T], reports, media bool) ([]T, domain.Availability, error) {
	ids, err := source.ListEnabledRegionIDs(ctx)
	if err != nil {
		return nil, domain.Availability{}, err
	}
	if ids == nil {
		ids = []T{}
	}
	return ids, domain.Status(reports, media, len(ids) > 0), nil
}
