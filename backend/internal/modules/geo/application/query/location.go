package query

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type BoundsReader interface {
	Bounds(context.Context, value.ID) (*contract.Bounds, error)
}

type GeocodingQuota interface {
	TakeSlot(context.Context, value.ID) (bool, error)
}

type Locations struct {
	Bounds   BoundsReader
	Quota    GeocodingQuota
	Coverage contract.Coverage
	Provider contract.Geocoder
	Timeout  time.Duration
}

func (s Locations) suggestions(region value.ID) Suggestions {
	return Suggestions{Provider: s.Provider, Timeout: s.Timeout, Covers: func(ctx context.Context, p contract.Point) (bool, error) {
		_, err := s.Coverage.Region(ctx, p, region)
		if errors.Is(err, contract.ErrOutsideCoverage) {
			return false, nil
		}
		return err == nil, err
	}}
}

func (s Locations) Search(ctx context.Context, account, region value.ID, text, locale string) ([]contract.Result, error) {
	if !account.Valid || !region.Valid || !domain.CleanText(text, contract.MinQueryChars, contract.MaxQueryChars) || !contract.ValidLocale(locale) {
		return nil, ErrInvalid
	}
	bounds, err := s.Bounds.Bounds(ctx, region)
	if err != nil {
		return nil, err
	}
	if bounds == nil {
		return nil, contract.ErrOutsideCoverage
	}
	if err = s.reserve(ctx, account); err != nil {
		return nil, err
	}
	return s.suggestions(region).Search(ctx, text, locale, *bounds)
}

func (s Locations) Reverse(ctx context.Context, account, region value.ID, point contract.Point, locale string) (*contract.Result, error) {
	if !account.Valid || !region.Valid || !point.Valid() || !contract.ValidLocale(locale) {
		return nil, ErrInvalid
	}
	if _, err := s.Coverage.Region(ctx, point, region); err != nil {
		return nil, err
	}
	if err := s.reserve(ctx, account); err != nil {
		return nil, err
	}
	return s.suggestions(region).Reverse(ctx, point, locale)
}

func (s Locations) reserve(ctx context.Context, account value.ID) error {
	if s.Provider == nil {
		return ErrUnavailable
	}
	ok, err := s.Quota.TakeSlot(ctx, account)
	if err != nil {
		return err
	}
	if !ok {
		return ErrRateLimited
	}
	return nil
}
