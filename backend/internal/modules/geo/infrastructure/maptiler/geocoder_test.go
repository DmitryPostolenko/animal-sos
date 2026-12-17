package maptiler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
)

const demoKey = "DEMO-test-credential"
const demoResult = `{"type":"FeatureCollection","features":[{"id":"demo.1","place_name":"DEMO address","center":[21.1,43.2]}]}`

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestMapTilerSearch(t *testing.T) {
	p := newGeocoder(demoKey, transportFunc(func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		if req.Method != http.MethodGet || req.URL.Scheme != "https" || req.URL.Host != "api.maptiler.com" ||
			req.URL.EscapedPath() != "/geocoding/DEMO%20%2F%20place%3F%23.json" || len(q) != 5 ||
			q.Get("bbox") != "20,42,22,44" || q.Get("language") != "uk" ||
			q.Get("limit") != "3" || q.Get("autocomplete") != "true" || q.Get("key") != demoKey ||
			len(req.Header) != 1 || req.Header.Get("Accept") != "application/json" {
			t.Fatal("incorrect request method, encoding, scope or metadata")
		}
		return response(http.StatusOK, `{"type":"FeatureCollection","features":[
			{"id":"demo.null","place_name":"DEMO invalid","center":[null,43.2]},
			{"id":"demo.1","place_name":"DEMO address","center":[21.1,43.2]},
			{"id":"demo.invalid","place_name":"DEMO invalid","center":[21.1,91]},
			{"id":"demo.extra","place_name":"DEMO extra","center":[21.1,43.2]}]}`), nil
	}))
	got, err := p.Search(t.Context(), "DEMO / place?#", "uk-UA", contract.Bounds{West: 20, South: 42, East: 22, North: 44}, 3)
	if err != nil || len(got) != 1 || got[0].ProviderRef != "demo.1" || got[0].Label != "DEMO address" ||
		got[0].Point != (contract.Point{Lon: 21.1, Lat: 43.2}) || got[0].AccuracyM != nil {
		t.Fatalf("unexpected DEMO response: %#v, %v", got, err)
	}
}

func TestMapTilerReverse(t *testing.T) {
	for _, body := range []string{demoResult, `{"type":"FeatureCollection","features":[]}`} {
		p := newGeocoder(demoKey, transportFunc(func(req *http.Request) (*http.Response, error) {
			q := req.URL.Query()
			if req.URL.EscapedPath() != "/geocoding/21.1,43.2.json" || len(q) != 2 ||
				q.Get("limit") != "1" || q.Get("key") != demoKey {
				t.Fatal("incorrect reverse request or non-ISO language sent")
			}
			return response(http.StatusOK, body), nil
		}))
		result, err := p.Reverse(t.Context(), contract.Point{Lon: 21.1, Lat: 43.2}, "zxx")
		if err != nil || (result != nil) != (body == demoResult) {
			t.Fatal("unexpected reverse result", err)
		}
	}
}

func TestProviderFailuresDoNotExposeRequest(t *testing.T) {
	for _, tt := range []struct {
		name string
		send transportFunc
	}{
		{"upstream status", func(*http.Request) (*http.Response, error) {
			return response(http.StatusTooManyRequests, demoKey), nil
		}},
		{"transport error", func(req *http.Request) (*http.Response, error) {
			return nil, errors.New(req.URL.String())
		}},
		{"oversized", func(*http.Request) (*http.Response, error) {
			return response(http.StatusOK, demoResult+strings.Repeat(" ", maxResponseBytes)), nil
		}},
		{"malformed envelope", func(*http.Request) (*http.Response, error) {
			return response(http.StatusOK, `{"type":"FeatureCollection","features":null}`), nil
		}},
		{"trailing content", func(*http.Request) (*http.Response, error) {
			return response(http.StatusOK, demoResult+demoResult), nil
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := newGeocoder(demoKey, tt.send)
			if result, err := p.Search(t.Context(), "DEMO private lookup", "en", contract.Bounds{}, 100); result != nil || err != errProvider {
				t.Fatal("provider failure was not replaced with the safe error")
			}
		})
	}
}

func TestProviderDoesNotFollowRedirect(t *testing.T) {
	requests := 0
	p := newGeocoder(demoKey, transportFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		if req.URL.Host != "api.maptiler.com" {
			t.Fatal("unexpected destination")
		}
		res := response(http.StatusFound, "")
		res.Header.Set("Location", "https://other.invalid/redirect")
		return res, nil
	}))
	if _, err := p.Search(t.Context(), "DEMO", "en", contract.Bounds{}, 1); err != errProvider || requests != 1 {
		t.Fatal("redirect was not refused")
	}
}

func TestProviderInheritsRequestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := newGeocoder(demoKey, transportFunc(func(req *http.Request) (*http.Response, error) {
		if _, ok := req.Context().Deadline(); !ok || req.Context().Err() != nil {
			t.Fatal("missing deadline or unexpectedly canceled request")
		}
		cancel()
		<-req.Context().Done()
		return nil, req.Context().Err()
	}))
	if _, err := p.Search(ctx, "DEMO", "en", contract.Bounds{}, 1); err != errProvider {
		t.Fatal("cancellation was not propagated and sanitized")
	}
}
