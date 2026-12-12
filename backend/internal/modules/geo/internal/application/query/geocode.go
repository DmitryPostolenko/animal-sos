package query

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/internal/domain"
)

var (
	ErrUnavailable = errors.New("geocoder unavailable")
	ErrRateLimited = errors.New("geocoding limit reached")
)

type Suggestions struct {
	Provider contract.Geocoder
	Timeout  time.Duration
	Covers   func(context.Context, contract.Point) (bool, error)
}

func (s Suggestions) Search(ctx context.Context, query, locale string, bounds contract.Bounds) ([]contract.Result, error) {
	probe, cancel := context.WithTimeout(ctx, s.Timeout)
	results, err := s.Provider.Search(probe, query, locale, bounds, contract.MaxSuggestions)
	expired := probe.Err() != nil
	cancel()
	if err != nil || expired {
		return nil, ErrUnavailable
	}
	items := make([]contract.Result, 0, contract.MaxSuggestions)
	for _, result := range results[:min(len(results), contract.MaxSuggestions)] {
		if !validResult(result) {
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

func (s Suggestions) Reverse(ctx context.Context, point contract.Point, locale string) (*contract.Result, error) {
	probe, cancel := context.WithTimeout(ctx, s.Timeout)
	result, err := s.Provider.Reverse(probe, point, locale)
	expired := probe.Err() != nil
	cancel()
	if err != nil || expired {
		return nil, ErrUnavailable
	}
	if result == nil || !validResult(*result) {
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

func validResult(result contract.Result) bool {
	return result.Point.Valid() && domain.ValidSuggestion(result.ProviderRef, result.Label, result.AccuracyM)
}
