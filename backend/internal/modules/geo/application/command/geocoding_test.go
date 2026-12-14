package command

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	demoAccount = value.ParseID("11111111-1111-4111-8111-111111111111")
	demoRegion  = value.ParseID("22222222-2222-4222-8222-222222222222")
	demoBounds  = contract.Bounds{West: -3, South: -2, East: 1, North: 2}
	demoResult  = contract.Result{Label: "DEMO", ProviderRef: "DEMO-ref"}
)

type lookupProbe struct {
	t           *testing.T
	calls       []string
	points      []contract.Point
	bounds      *contract.Bounds
	denied      bool
	boundsErr   error
	quotaErr    error
	providerErr error
	results     []contract.Result
	coverage    []error
	providerCtx context.Context
}

func lookupFixture(t *testing.T) (Geocoding, *lookupProbe) {
	p := &lookupProbe{t: t, bounds: &demoBounds}
	return Geocoding{Bounds: p, Quota: p, Region: p.Region, Provider: p, Timeout: time.Second}, p
}

func (p *lookupProbe) Bounds(_ context.Context, id value.ID) (*contract.Bounds, error) {
	p.calls = append(p.calls, "bounds")
	if id != demoRegion {
		p.t.Fatal("wrong bounds scope")
	}
	return p.bounds, p.boundsErr
}

func (p *lookupProbe) TakeSlot(_ context.Context, id value.ID) (bool, error) {
	p.calls = append(p.calls, "slot")
	if id != demoAccount {
		p.t.Fatal("wrong quota scope")
	}
	return !p.denied, p.quotaErr
}

func (p *lookupProbe) Region(ctx context.Context, point contract.Point, id value.ID) (value.ID, error) {
	p.calls = append(p.calls, "region")
	p.points = append(p.points, point)
	if id != demoRegion || ctx != p.t.Context() || ctx.Err() != nil {
		p.t.Fatal("lost requested region or parent request context")
	}
	if p.providerCtx != nil && p.providerCtx.Err() == nil {
		p.t.Fatal("provider context still active during filtering")
	}
	if i := len(p.points) - 1; i < len(p.coverage) && p.coverage[i] != nil {
		return value.ID{}, p.coverage[i]
	}
	return id, nil
}

func (p *lookupProbe) Search(ctx context.Context, _ string, locale string, bounds contract.Bounds, limit int) ([]contract.Result, error) {
	p.calls = append(p.calls, "search")
	p.providerCtx = ctx
	if bounds != demoBounds || limit != 10 || locale != "en" {
		p.t.Fatal("lost bounds, locale or provider limit")
	}
	return p.results, p.providerErr
}

func (p *lookupProbe) Reverse(ctx context.Context, point contract.Point, locale string) (*contract.Result, error) {
	p.calls = append(p.calls, "reverse")
	p.providerCtx = ctx
	if len(p.points) == 0 || point != p.points[0] || locale != "en" {
		p.t.Fatal("lost confirmed point or locale")
	}
	if len(p.results) == 0 {
		return nil, p.providerErr
	}
	return &p.results[0], p.providerErr
}

func TestGeocodingOrder(t *testing.T) {
	failure := errors.New("DEMO storage or provider failure")
	for _, tc := range []struct {
		name      string
		setup     func(*Geocoding, *lookupProbe)
		wantErr   error
		wantCalls string
	}{
		{"disabled region", func(_ *Geocoding, p *lookupProbe) { p.bounds = nil }, contract.ErrOutsideCoverage, "bounds"},
		{"bounds failure", func(_ *Geocoding, p *lookupProbe) { p.boundsErr = failure }, failure, "bounds"},
		{"no provider", func(s *Geocoding, _ *lookupProbe) { s.Provider = nil }, ErrUnavailable, "bounds"},
		{"quota failure", func(_ *Geocoding, p *lookupProbe) { p.quotaErr = failure }, failure, "bounds slot"},
		{"rate limited", func(_ *Geocoding, p *lookupProbe) { p.denied = true }, ErrRateLimited, "bounds slot"},
		{"provider failure", func(_ *Geocoding, p *lookupProbe) { p.providerErr = failure }, ErrUnavailable, "bounds slot search"},
		{"late success", func(s *Geocoding, _ *lookupProbe) { s.Timeout = 0 }, ErrUnavailable, "bounds slot search"},
		{"partial coverage failure", func(_ *Geocoding, p *lookupProbe) { p.coverage = []error{nil, failure} }, ErrUnavailable, "bounds slot search region region"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, p := lookupFixture(t)
			p.results = []contract.Result{demoResult, demoResult, demoResult}
			tc.setup(&s, p)
			got, err := s.Search(t.Context(), demoAccount, demoRegion, "DEMO", "en")
			if got != nil || !errors.Is(err, tc.wantErr) || strings.Join(p.calls, " ") != tc.wantCalls {
				t.Fatalf("unexpected search result, error or order: %v", p.calls)
			}
		})
	}
}

func TestGeocodingFreshCoverage(t *testing.T) {
	for _, count := range []int{0, 1, 10, 11} {
		t.Run(fmt.Sprintf("%d candidates", count), func(t *testing.T) {
			s, p := lookupFixture(t)
			for i := range count {
				result := demoResult
				result.Point.Lat = float64(i) / 10
				p.results = append(p.results, result)
			}
			items, err := s.Search(t.Context(), demoAccount, demoRegion, "DEMO", "en")
			checked := min(count, 10)
			if err != nil || items == nil || !slices.Equal(items, p.results[:checked]) ||
				len(p.points) != checked || strings.Join(p.calls, " ") != "bounds slot search"+strings.Repeat(" region", checked) {
				t.Fatal("expected one reservation and one live read per first-ten candidate")
			}
		})
	}

	s, p := lookupFixture(t)
	second := demoResult
	second.Point.Lon = 1
	// The same point can become unavailable between two results. An
	// invalid result or a candidate beyond the first ten needs no read.
	p.results = []contract.Result{0: demoResult, 2: demoResult, 3: second, 9: second, 10: demoResult}
	p.coverage = []error{nil, fmt.Errorf("disabled: %w", contract.ErrOutsideCoverage), nil, nil}
	items, err := s.Search(t.Context(), demoAccount, demoRegion, "DEMO", "en")
	if err != nil || !slices.Equal(items, []contract.Result{demoResult, second, second}) ||
		!slices.Equal(p.points, []contract.Point{demoResult.Point, demoResult.Point, second.Point, second.Point}) {
		t.Fatal("lost fresh per-result scope, order, duplicates or first-ten cutoff")
	}
}

func TestGeocodingReverse(t *testing.T) {
	point := contract.Point{Lon: -2}
	failure := errors.New("DEMO failure")
	for _, tc := range []struct {
		name                 string
		coverage             []error
		results              []contract.Result
		providerErr, wantErr error
		wantResult           bool
		wantCalls            string
	}{
		{"outside input", []error{contract.ErrOutsideCoverage}, nil, nil, contract.ErrOutsideCoverage, false, "region"},
		{"input failure", []error{failure}, nil, nil, failure, false, "region"},
		{"provider failure", nil, []contract.Result{demoResult}, failure, ErrUnavailable, false, "region slot reverse"},
		{"empty", nil, nil, nil, nil, false, "region slot reverse"},
		{"invalid", nil, []contract.Result{{}}, nil, nil, false, "region slot reverse"},
		{"disabled after lookup", []error{nil, contract.ErrOutsideCoverage}, []contract.Result{demoResult}, nil, nil, false, "region slot reverse region"},
		{"result failure", []error{nil, failure}, []contract.Result{demoResult}, nil, ErrUnavailable, false, "region slot reverse region"},
		{"covered", nil, []contract.Result{demoResult}, nil, nil, true, "region slot reverse region"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, p := lookupFixture(t)
			p.results, p.coverage, p.providerErr = tc.results, tc.coverage, tc.providerErr
			got, err := s.Reverse(t.Context(), demoAccount, demoRegion, point, "en")
			if !errors.Is(err, tc.wantErr) || (got != nil) != tc.wantResult || got != nil && *got != demoResult ||
				strings.Join(p.calls, " ") != tc.wantCalls || p.points[0] != point || len(p.points) == 2 && p.points[1] != demoResult.Point {
				t.Fatalf("unexpected reverse result, error or ordering: %v", p.calls)
			}
		})
	}
}

func TestGeocodingValidation(t *testing.T) {
	s, p := lookupFixture(t)
	for _, text := range []string{"ab", "  ab ", strings.Repeat("я", 201), "DE\x00MO", "DE\xffMO"} {
		if _, err := s.Search(t.Context(), demoAccount, demoRegion, text, "en"); !errors.Is(err, ErrInvalidGeocoding) {
			t.Fatal("invalid search accepted")
		}
	}
	for _, invalid := range []struct {
		account, region value.ID
		locale          string
	}{
		{value.ID{}, demoRegion, "en"}, {demoAccount, value.ID{}, "en"}, {demoAccount, demoRegion, "?"},
	} {
		if _, err := s.Search(t.Context(), invalid.account, invalid.region, "DEMO", invalid.locale); !errors.Is(err, ErrInvalidGeocoding) {
			t.Fatal("invalid search scope accepted")
		}
		if _, err := s.Reverse(t.Context(), invalid.account, invalid.region, contract.Point{}, invalid.locale); !errors.Is(err, ErrInvalidGeocoding) {
			t.Fatal("invalid reverse scope accepted")
		}
	}
	if _, err := s.Reverse(t.Context(), demoAccount, demoRegion, contract.Point{Lon: 181}, "en"); !errors.Is(err, ErrInvalidGeocoding) {
		t.Fatal("invalid reverse point accepted")
	}
	if len(p.calls) != 0 {
		t.Fatal("invalid request reached a dependency")
	}
	badAccuracy, negative, large, limit := math.NaN(), -1.0, 40_000_001.0, 40_000_000.0
	edge := contract.Result{Label: strings.Repeat("я", 300), ProviderRef: strings.Repeat("я", 255), AccuracyM: &limit}
	p.results = []contract.Result{
		edge,
		{Label: "DEMO", ProviderRef: "ref", AccuracyM: &badAccuracy},
		{Label: "DEMO", ProviderRef: "ref", AccuracyM: &large},
		{Label: "DEMO", ProviderRef: "ref", AccuracyM: &negative},
		{Label: "DEMO", ProviderRef: "ref", Point: contract.Point{Lat: 91}},
		{Label: "DEMO", ProviderRef: "ref\n"},
		{Label: "DEMO", ProviderRef: edge.ProviderRef + "a"},
		{Label: edge.Label + "a", ProviderRef: "ref"},
		{Label: "DE\xffMO", ProviderRef: "ref"},
	}
	items, err := s.Search(t.Context(), demoAccount, demoRegion, strings.Repeat("я", 200), "en")
	if err != nil || !slices.Equal(items, []contract.Result{edge}) || len(p.points) != 1 {
		t.Fatal("invalid result reached coverage or valid Unicode was rejected")
	}
}

func TestGeocodingSharedQuota(t *testing.T) {
	s, p := lookupFixture(t)
	p.results = []contract.Result{demoResult}
	s.Timeout = 0
	if got, err := s.Reverse(t.Context(), demoAccount, demoRegion, contract.Point{}, "en"); got != nil || !errors.Is(err, ErrUnavailable) {
		t.Fatal("accepted result after provider deadline")
	}
	p.denied = true
	if got, err := s.Search(t.Context(), demoAccount, demoRegion, "DEMO", "en"); got != nil || !errors.Is(err, ErrRateLimited) {
		t.Fatal("search bypassed shared account quota")
	}
	if strings.Join(p.calls, " ") != "region slot reverse bounds slot" {
		t.Fatalf("unexpected reservation sequence: %v", p.calls)
	}
}
