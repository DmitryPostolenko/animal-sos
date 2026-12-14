package geo_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

const demoRegion = "11111111-1111-4111-8111-111111111111"

func directoryHTTP(t *testing.T, deps geo.Dependencies) func(string, int) []byte {
	t.Helper()
	router := gin.New()
	geo.New(deps, [32]byte{1}).Register(router.Group("/api/v1"))
	return func(path string, status int) []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/"+path, nil))
		if rec.Code != status || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("directory response: status %d, cache policy %q", rec.Code, rec.Header().Get("Cache-Control"))
		}
		return rec.Body.Bytes()
	}
}

// Pin the original wire representation, including the synthetic cursor, nullable
// keys, array shape and timestamp precision, not the application's Go structs.
func assertDirectoryPage(t *testing.T, body []byte, expected string) {
	t.Helper()
	var want bytes.Buffer
	if err := json.Compact(&want, []byte(expected)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, want.Bytes()) {
		t.Fatalf("expected %s, got %s", want.Bytes(), body)
	}
}

// This reader has no contact, spatial, quota or database operations.
type regionPage struct {
	rows         []query.Region
	err          error
	after        value.ID
	limit, calls int
}

func (r *regionPage) Regions(_ context.Context, after value.ID, limit int) ([]query.Region, error) {
	r.after, r.limit, r.calls = after, limit, r.calls+1
	return r.rows, r.err
}

func TestRegionReaderThroughHTTP(t *testing.T) {
	const path = "regions?limit=1"
	const next = "ERERERERQRGBEREREREREcc-WGEcas7_e4KiKTqPsxWqoBDqmuiMFniy8wjLaYWr"
	id := value.ParseID(demoRegion)
	source := &regionPage{rows: []query.Region{{
		ID: id, Name: "DEMO", Enabled: true, Timezone: "UTC", Locale: "en",
		Polygon:       contract.Polygon{{{}, {Lat: 1}, {Lon: 2}, {}}},
		OperatorHours: []byte(`[{"day_of_week":1,"opens_at":"08:00","closes_at":"16:00"}]`),
	}, {}}}
	get := directoryHTTP(t, geo.Dependencies{Regions: source})
	assertDirectoryPage(t, get(path, http.StatusOK), `{"items":[{
		"id":"`+demoRegion+`","name":"DEMO",
		"polygon":[[{"lat":0,"lon":0},{"lat":1,"lon":0},{"lat":0,"lon":2},{"lat":0,"lon":0}]],
		"enabled":true,"timezone":"UTC",
		"operator_hours":[{"day_of_week":1,"opens_at":"08:00","closes_at":"16:00"}],"locale":"en"
	}],"next_cursor":"`+next+`"}`)
	if source.after.Valid || source.limit != 2 {
		t.Fatal("expected a two-row lookahead")
	}
	source.rows = nil
	assertDirectoryPage(t, get(path+"&cursor="+next, http.StatusOK), `{"items":[],"next_cursor":null}`)
	if source.after != id || source.limit != 2 {
		t.Fatal("cursor did not resume after the last displayed region")
	}
	get(path+"&cursor=invalid", http.StatusBadRequest)
	if source.calls != 2 {
		t.Fatal("invalid cursor reached the reader")
	}
	source.rows, source.err = []query.Region{{ID: id, Name: "DEMO"}}, errors.New("internal directory error")
	body := get(path, http.StatusServiceUnavailable)
	if !bytes.Contains(body, []byte("PROVIDER_UNAVAILABLE")) || bytes.Contains(body, []byte("DEMO")) ||
		bytes.Contains(body, []byte(source.err.Error())) || bytes.Contains(body, []byte(id.String())) {
		t.Fatal("partial or private directory failure escaped")
	}
}

type contactPage struct {
	rows   []query.Contact
	after  value.ID
	exists bool
}

func (c *contactPage) Exists(_ context.Context, id value.ID) (bool, error) {
	return c.exists && id.String() == demoRegion, nil
}

func (c *contactPage) Contacts(_ context.Context, region, after value.ID, category, capability string, limit int) ([]query.Contact, error) {
	if region.String() != demoRegion || category != "transport" || capability != "transport" || limit != 2 {
		return nil, errors.New("unexpected contact query")
	}
	c.after = after
	return c.rows, nil
}

func TestContactReaderThroughHTTP(t *testing.T) {
	const path = "regional-contacts?limit=1&region_id=" + demoRegion + "&category=transport&capability=transport"
	const next = "IiIiIiIiQiKCIiIiIiIiIgXR2WPl0b2zdnoaf8hOzhyJpVYp64hfOhnV9MHzoIYx"
	id := value.ParseID("22222222-2222-4222-8222-222222222222")
	at := time.Date(2026, 12, 1, 10, 30, 0, 123456000, time.UTC)
	expires := at.Add(time.Hour)
	org, url := "DEMO", "https://example.invalid/"
	source := &contactPage{exists: true, rows: []query.Contact{{
		ID: id, RegionID: value.ParseID(demoRegion), Category: "transport", Capabilities: []string{"transport"},
		OrganizationName: &org, Name: "DEMO contact", URL: &url, Hours: []byte("[]"),
		VerifiedAt: &at, ExpiresAt: &expires, VerificationStatus: "expired",
	}, {}}}
	get := directoryHTTP(t, geo.Dependencies{Contacts: source})
	assertDirectoryPage(t, get(path, http.StatusOK), `{"items":[{
		"id":"22222222-2222-4222-8222-222222222222","region_id":"`+demoRegion+`",
		"category":"transport","capabilities":["transport"],"organization_name":"DEMO","name":"DEMO contact",
		"phone":null,"url":"https://example.invalid/","hours":[],"verified_at":"2026-12-01T10:30:00.123456Z",
		"expires_at":"2026-12-01T11:30:00.123456Z","verification_status":"expired"
	}],"next_cursor":"`+next+`"}`)
	source.rows = nil
	assertDirectoryPage(t, get(path+"&cursor="+next, http.StatusOK), `{"items":[],"next_cursor":null}`)
	if source.after != id {
		t.Fatal("contact cursor did not resume at the expected ID")
	}
	source.exists = false
	if !bytes.Contains(get(path, http.StatusNotFound), []byte("NOT_FOUND")) {
		t.Fatal("a retired region must not return its old contacts")
	}
}
