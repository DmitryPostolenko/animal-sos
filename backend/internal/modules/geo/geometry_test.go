package geo_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type pointReader struct {
	query.SpatialReader
	seen []contract.Point
}

func (s *pointReader) Resolve(_ context.Context, p contract.Point, id value.ID) (value.ID, error) {
	s.seen = append(s.seen, p)
	return id, nil
}

func TestStrictPointRequests(t *testing.T) {
	id := value.ParseID(demoRegion)
	reader := &pointReader{}
	router := gin.New()
	geo.New(geo.Dependencies{
		Spatial: reader,
		Account: func(context.Context, identity.Credentials) (value.ID, error) { return id, nil },
	}, [32]byte{}).Register(router.Group("/api/v1"))
	for _, path := range []string{"validate", "reverse"} {
		t.Run(path, func(t *testing.T) {
			request := func(point string, status int, code string) {
				t.Helper()
				extra := ""
				if path == "reverse" {
					extra = `,"locale":"en"`
				}
				raw := `{"region_id":"` + demoRegion + `","point":` + point + extra + `}`
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/geo/"+path, strings.NewReader(raw))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != status || rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), code) {
					t.Fatalf("unexpected point response: status %d, expected %d (%s)", rec.Code, status, code)
				}
			}
			reader.seen = nil
			for _, point := range []string{
				`null`, `[]`, `{}`, `{"lat":1}`, `{"lat":0,"Lon":2}`,
				`{"lat":0,"lon":2,"source":"gps"}`, `{"lat":1,"l\u0061t":2,"lon":2}`,
				`{"lat":null,"lon":2}`, `{"lat":0,"lon":"2"}`,
				`{"lat":-91,"lon":2}`, `{"lat":0,"lon":181}`, `{"lat":1e309,"lon":2}`,
			} {
				request(point, http.StatusBadRequest, "VALIDATION_FAILED")
			}
			if len(reader.seen) != 0 {
				t.Fatal("malformed point reached coverage")
			}
			const valid = `{"lon":-180,"l\u0061t":90}`
			if path == "validate" {
				request(valid, http.StatusOK, demoRegion)
			} else {
				// A valid reverse lookup reaches coverage even with no configured provider.
				request(valid, http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE")
			}
			if len(reader.seen) != 1 || reader.seen[0] != (contract.Point{Lat: 90, Lon: -180}) {
				t.Fatal("coverage did not receive the supplied latitude and longitude")
			}
		})
	}
}
