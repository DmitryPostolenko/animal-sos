package query

import (
	"context"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

type suggestions []contract.Result

func (s suggestions) Search(context.Context, string, string, contract.Bounds, int) ([]contract.Result, error) {
	return s, nil
}

func (s suggestions) Reverse(context.Context, contract.Point, string) (*contract.Result, error) {
	return &s[0], nil
}

func TestGeocodingRequiresValidAndCoveredSuggestions(t *testing.T) {
	provider := suggestions{{Label: "Outside", ProviderRef: "a"}, {Label: "Invalid"}, {Label: "Inside", ProviderRef: "b", Point: contract.Point{Lat: 1}}}
	checks := 0
	s := Suggestions{Provider: provider, Timeout: time.Second, Covers: func(_ context.Context, p contract.Point) (bool, error) { checks++; return p.Lat > 0, nil }}
	list, err := s.Search(t.Context(), "demo", "en", contract.Bounds{})
	if err != nil || len(list) != 1 || list[0].ProviderRef != "b" || checks != 2 {
		t.Error("incorrect search filtering")
	}
	if r, err := s.Reverse(t.Context(), contract.Point{}, "en"); err != nil || r != nil {
		t.Error("returned an out-of-region suggestion")
	}
}
