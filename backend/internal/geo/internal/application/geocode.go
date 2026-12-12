package application

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo/internal/domain"
)

// Geocoder returns draft suggestions. Implementations must honor cancellation
// and limit the number of results. The Docker stack leaves it unconfigured.
type Geocoder interface {
	Search(ctx context.Context, query, locale string, bounds domain.Bounds, limit int) ([]domain.Result, error)
	Reverse(ctx context.Context, point domain.Point, locale string) (*domain.Result, error)
}

const geocoderResultLimit = 10

var (
	ErrUnavailable = errors.New("geocoder unavailable")
	ErrRateLimited = errors.New("geocoding limit reached")
)

type Suggestions struct {
	Provider Geocoder
	Timeout  time.Duration
	Covers   func(context.Context, domain.Point) (bool, error)
}

func (s Suggestions) Search(ctx context.Context, query, locale string, bounds domain.Bounds) ([]domain.Result, error) {
	probe, cancel := context.WithTimeout(ctx, s.Timeout)
	results, err := s.Provider.Search(probe, query, locale, bounds, geocoderResultLimit)
	expired := probe.Err() != nil
	cancel()
	if err != nil || expired {
		return nil, ErrUnavailable
	}
	items := make([]domain.Result, 0, geocoderResultLimit)
	for _, result := range results[:min(len(results), geocoderResultLimit)] {
		if !domain.ValidResult(result) {
			continue
		}
		allowed, err := s.Covers(ctx, result.Point)
		if err != nil {
			return nil, ErrUnavailable
		}
		if allowed {
			items = append(items, result)
		}
	}
	return items, nil
}

func (s Suggestions) Reverse(ctx context.Context, point domain.Point, locale string) (*domain.Result, error) {
	probe, cancel := context.WithTimeout(ctx, s.Timeout)
	result, err := s.Provider.Reverse(probe, point, locale)
	expired := probe.Err() != nil
	cancel()
	if err != nil || expired {
		return nil, ErrUnavailable
	}
	if result == nil || !domain.ValidResult(*result) {
		return nil, nil
	}
	allowed, err := s.Covers(ctx, result.Point)
	if err != nil {
		return nil, ErrUnavailable
	}
	if !allowed {
		return nil, nil
	}
	return result, nil
}
