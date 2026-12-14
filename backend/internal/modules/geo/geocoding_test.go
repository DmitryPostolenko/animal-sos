package geo_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type demoGeocoder struct {
	pointReader
	slots, lookups int
	result         *contract.Result
	err            error
	text           string
	budget         time.Duration
}

func (*demoGeocoder) Bounds(context.Context, value.ID) (*contract.Bounds, error) {
	return &contract.Bounds{}, nil
}

func (p *demoGeocoder) TakeSlot(context.Context, value.ID) (bool, error) {
	p.slots++
	return p.slots <= 5, nil
}

func (p *demoGeocoder) Search(ctx context.Context, text, _ string, _ contract.Bounds, _ int) ([]contract.Result, error) {
	p.lookups++
	p.text = text
	deadline, _ := ctx.Deadline()
	p.budget = time.Until(deadline)
	if p.result == nil {
		return nil, p.err
	}
	return []contract.Result{*p.result}, p.err
}

func (p *demoGeocoder) Reverse(context.Context, contract.Point, string) (*contract.Result, error) {
	p.lookups++
	return p.result, p.err
}

func TestGeocodingHTTP(t *testing.T) {
	p := &demoGeocoder{}
	router := gin.New()
	var authErr error = identity.ErrRequired
	geo.New(geo.Dependencies{
		Spatial: p, Bounds: p, Quota: p, Geocoder: p,
		Account: func(context.Context, identity.Credentials) (value.ID, error) {
			return value.ParseID(demoRegion), authErr
		},
	}, [32]byte{}).Register(router.Group("/api/v1"))

	const search = `{"region_id":"` + demoRegion + `","query":"  DEMO private  ","locale":"en"}`
	const reverse = `{"region_id":"` + demoRegion + `","point":{"lat":1,"lon":2},"locale":"en"}`
	post := func(path, body string, status int, want string) {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/geo/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s response status %d, expected %d and no-store", path, rec.Code, status)
		}
		got := rec.Body.String()
		if status == http.StatusOK {
			if got != want {
				t.Fatal("changed private geocoding response")
			}
			return
		}
		if !strings.Contains(got, `"code":"`+want+`"`) || strings.Contains(got, "DEMO") {
			t.Fatal("wrong public error or private input, result or provider details leaked")
		}
		if status == http.StatusTooManyRequests && (rec.Header().Get("Retry-After") != "60" || !strings.Contains(got, `"retry_after_seconds":60`)) {
			t.Fatal("missing or incorrect retry delay")
		}
	}
	post("search", "{}", 401, "AUTH_REQUIRED")
	authErr = nil
	post("search", strings.Replace(search, "DEMO private", "ab", 1), 400, "VALIDATION_FAILED")
	post("search", search, 200, `{"items":[]}`)
	if p.text != "DEMO private" || p.budget <= 0 || p.budget > 1500*time.Millisecond {
		t.Fatal("search lost trimming or provider deadline")
	}
	post("reverse", reverse, 200, `{"result":null}`)
	p.result = &contract.Result{ProviderRef: "DEMO-ref", Label: "DEMO"}
	const suggestion = `{"provider_ref":"DEMO-ref","label":"DEMO","point":{"lat":0,"lon":0},"accuracy_m":null}`
	post("search", search, 200, `{"items":[`+suggestion+`]}`)
	post("reverse", reverse, 200, `{"result":`+suggestion+`}`)
	p.err = errors.New("DEMO private provider failure")
	post("search", search, 503, "PROVIDER_UNAVAILABLE")
	post("reverse", reverse, 429, "RATE_LIMITED")
	if p.slots != 6 || p.lookups != 5 {
		t.Fatal("failed or denied call bypassed the shared reservation")
	}
}
