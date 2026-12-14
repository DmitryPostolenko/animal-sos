package command

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	ErrInvalidGeocoding = errors.New("invalid geocoding request")
	ErrUnavailable      = errors.New("geocoder unavailable")
	ErrRateLimited      = errors.New("geocoding limit reached")
)

type BoundsReader interface {
	Bounds(context.Context, value.ID) (*contract.Bounds, error)
}

type GeocodingQuota interface {
	TakeSlot(context.Context, value.ID) (bool, error)
}

// Geocoding spends one account slot per provider request. Manual point
// validation and the public directory do not use this command.
type Geocoding struct {
	Bounds   BoundsReader
	Quota    GeocodingQuota
	Region   func(context.Context, contract.Point, value.ID) (value.ID, error)
	Provider contract.Geocoder
	Timeout  time.Duration
}

func (s Geocoding) Search(ctx context.Context, account, region value.ID, text, locale string) ([]contract.Result, error) {
	text = strings.TrimSpace(text)
	if !account.Valid || !region.Valid || !cleanText(text, contract.MinQueryChars, contract.MaxQueryChars) || !contract.ValidLocale(locale) {
		return nil, ErrInvalidGeocoding
	}
	bounds, err := s.Bounds.Bounds(ctx, region)
	if err != nil {
		return nil, err
	}
	if bounds == nil {
		return nil, contract.ErrOutsideCoverage
	}
	results, err := meteredLookup(ctx, s, account, func(probe context.Context, provider contract.Geocoder) ([]contract.Result, error) {
		return provider.Search(probe, text, locale, *bounds, contract.MaxSuggestions)
	})
	if err != nil {
		return nil, err
	}
	// Cap before filtering. Check even repeated points against live policy.
	items := make([]contract.Result, 0, contract.MaxSuggestions)
	for _, result := range results[:min(len(results), contract.MaxSuggestions)] {
		allowed, err := s.accept(ctx, region, result)
		if err != nil {
			return nil, err
		}
		if allowed {
			items = append(items, result)
		}
	}
	return items, nil
}

func (s Geocoding) Reverse(ctx context.Context, account, region value.ID, point contract.Point, locale string) (*contract.Result, error) {
	if !account.Valid || !region.Valid || !point.Valid() || !contract.ValidLocale(locale) {
		return nil, ErrInvalidGeocoding
	}
	if _, err := s.Region(ctx, point, region); err != nil {
		return nil, err
	}
	result, err := meteredLookup(ctx, s, account, func(probe context.Context, provider contract.Geocoder) (*contract.Result, error) {
		return provider.Reverse(probe, point, locale)
	})
	if err != nil || result == nil {
		return nil, err
	}
	allowed, err := s.accept(ctx, region, *result)
	if err != nil || !allowed {
		return nil, err
	}
	return result, nil
}

// The quota write stands even on timeout. Only the provider runs under the
// shorter deadline; coverage checks use the original request context.
func meteredLookup[T any](
	ctx context.Context, s Geocoding, account value.ID,
	call func(context.Context, contract.Geocoder) (T, error),
) (T, error) {
	var empty T
	if s.Provider == nil {
		return empty, ErrUnavailable
	}
	ok, err := s.Quota.TakeSlot(ctx, account)
	if err != nil {
		return empty, err
	}
	if !ok {
		return empty, ErrRateLimited
	}
	probe, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	result, err := call(probe, s.Provider)
	if err != nil || probe.Err() != nil {
		return empty, ErrUnavailable
	}
	return result, nil
}

func (s Geocoding) accept(ctx context.Context, region value.ID, result contract.Result) (bool, error) {
	if !validSuggestion(result) {
		return false, nil
	}
	_, err := s.Region(ctx, result.Point, region)
	if errors.Is(err, contract.ErrOutsideCoverage) {
		return false, nil
	}
	if err != nil {
		return false, ErrUnavailable
	}
	return true, nil
}

func validSuggestion(result contract.Result) bool {
	accuracy := result.AccuracyM
	return result.Point.Valid() && cleanText(result.ProviderRef, 1, 255) && cleanText(result.Label, 1, 300) &&
		(accuracy == nil || (*accuracy >= 0 && *accuracy <= 40_000_000))
}

func cleanText(input string, minLength, maxLength int) bool {
	length := utf8.RuneCountInString(input)
	return utf8.ValidString(input) && length >= minLength && length <= maxLength &&
		!strings.ContainsFunc(input, unicode.IsControl)
}
