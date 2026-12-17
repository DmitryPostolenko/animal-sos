// Package maptiler adapts MapTiler Cloud's draft address suggestions to Geo.
package maptiler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

const maxResponseBytes = 256 << 10

var errProvider = errors.New("geocoding provider request failed")

type Geocoder struct {
	key    string
	client http.Client
}

func New(key string) *Geocoder {
	return newGeocoder(key, &http.Transport{
		TLSHandshakeTimeout:    1500 * time.Millisecond,
		ResponseHeaderTimeout:  1500 * time.Millisecond,
		MaxResponseHeaderBytes: 16 << 10,
		IdleConnTimeout:        30 * time.Second,
	})
}

func newGeocoder(key string, transport http.RoundTripper) *Geocoder {
	return &Geocoder{key: key, client: http.Client{
		Transport: transport,
		Timeout:   1500 * time.Millisecond,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (g *Geocoder) Search(ctx context.Context, query, locale string, bounds contract.Bounds, limit int) ([]contract.Result, error) {
	limit = min(max(limit, 1), contract.MaxSuggestions)
	params := url.Values{
		"autocomplete": {"true"},
		"bbox": {strings.Join([]string{coordinate(bounds.West), coordinate(bounds.South),
			coordinate(bounds.East), coordinate(bounds.North)}, ",")},
	}
	return g.lookup(ctx, query, url.PathEscape(query), locale, params, limit)
}

func (g *Geocoder) Reverse(ctx context.Context, point contract.Point, locale string) (*contract.Result, error) {
	query := coordinate(point.Lon) + "," + coordinate(point.Lat)
	results, err := g.lookup(ctx, query, query, locale, url.Values{}, 1)
	if err != nil || len(results) == 0 {
		return nil, err
	}
	return &results[0], nil
}

func (g *Geocoder) lookup(ctx context.Context, query, escapedQuery, locale string, params url.Values, limit int) ([]contract.Result, error) {
	params.Set("key", g.key)
	params.Set("limit", strconv.Itoa(limit))
	if language, _, _ := strings.Cut(locale, "-"); len(language) == 2 && contract.ValidLocale(language) {
		params.Set("language", strings.ToLower(language))
	}
	endpoint := url.URL{
		Scheme: "https", Host: "api.maptiler.com",
		Path: "/geocoding/" + query + ".json", RawPath: "/geocoding/" + escapedQuery + ".json",
		RawQuery: params.Encode(),
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, errProvider
	}
	req.Header.Set("Accept", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		// net/http errors can include the request URL with a query, point and key.
		return nil, errProvider
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errProvider
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil || len(data) > maxResponseBytes {
		return nil, errProvider
	}
	var result struct {
		Type     string    `json:"type"`
		Features []feature `json:"features"`
	}
	if json.Unmarshal(data, &result) != nil || result.Type != "FeatureCollection" || result.Features == nil {
		return nil, errProvider
	}
	items := make([]contract.Result, 0, limit)
	for _, f := range result.Features[:min(len(result.Features), limit)] {
		if len(f.Center) != 2 || f.Center[0] == nil || f.Center[1] == nil {
			continue
		}
		item := contract.Result{ProviderRef: f.ID, Label: f.Name, Point: contract.Point{Lon: *f.Center[0], Lat: *f.Center[1]}}
		if !item.Point.Valid() || item.ProviderRef == "" || item.Label == "" {
			continue
		}
		// The provider does not return a positional uncertainty in meters.
		items = append(items, item)
	}
	return items, nil
}

type feature struct {
	ID     string     `json:"id"`
	Name   string     `json:"place_name"`
	Center []*float64 `json:"center"`
}

func coordinate(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
