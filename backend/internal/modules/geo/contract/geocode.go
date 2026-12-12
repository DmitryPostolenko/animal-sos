package contract

import (
	"context"
)

type Bounds struct {
	West, South, East, North float64
}

type Result struct {
	ProviderRef string   `json:"provider_ref"`
	Label       string   `json:"label"`
	Point       Point    `json:"point"`
	AccuracyM   *float64 `json:"accuracy_m"`
}

// Geocoder returns draft suggestions. Implementations must honor cancellation
// and limit the number of results. The Docker stack leaves it unconfigured.
type Geocoder interface {
	Search(ctx context.Context, query, locale string, bounds Bounds, limit int) ([]Result, error)
	Reverse(ctx context.Context, point Point, locale string) (*Result, error)
}

const (
	MinQueryChars  = 3
	MaxQueryChars  = 200
	MaxSuggestions = 10
)
