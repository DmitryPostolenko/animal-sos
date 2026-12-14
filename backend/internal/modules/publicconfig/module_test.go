package publicconfig

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type regionSource struct {
	ids []value.ID
	err error
}

func (s *regionSource) ListEnabledRegionIDs(context.Context) ([]value.ID, error) {
	return s.ids, s.err
}

// Compare exact keys and values, including nulls and empty arrays, independently
// of field order and the application's representation.
func assertConfigJSON(t *testing.T, body []byte, want string) {
	t.Helper()
	var got, expected any
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &got); err != nil || !reflect.DeepEqual(got, expected) {
		t.Fatalf("unexpected public configuration: %s (decode error: %v)", body, err)
	}
}

func TestConfigReadsCurrentCoverage(t *testing.T) {
	regions := &regionSource{}
	router := gin.New()
	Register(router, regions, Config{
		AllowReports: true, AllowMedia: true,
		TermsVersion: "demo-terms", PrivacyVersion: "demo-privacy", UGCRulesVersion: "demo-rules",
	})
	get := func(want int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/config", nil))
		if rec.Code != want || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("GET /config: status %d, headers %v", rec.Code, rec.Header())
		}
		return rec
	}

	const response = `{
		"flags": {
			"reports_enabled": %t, "media_upload_enabled": %t,
			"support_one_time_enabled": false, "support_monthly_enabled": false, "geocoding_enabled": false
		},
		"limits": {
			"case_creation_per_hour": 5, "list_default": 30, "list_max": 100, "public_viewport_max_items": 500,
			"geocode_min_query_chars": 3, "geocode_max_query_chars": 200, "geocode_search_debounce_ms": 400,
			"geocode_search_max_results": 10, "geocode_requests_per_minute": 30
		},
		"enabled_region_ids": %s, "terms_version": "demo-terms", "privacy_version": "demo-privacy",
		"ugc_rules_version": "demo-rules", "service_mode": %q, "service_message_key": %s
	}`
	const regionID = "11111111-1111-4111-8111-111111111111"
	id := value.ParseID(regionID)
	regions.ids = []value.ID{id}
	assertConfigJSON(t, get(http.StatusOK).Body.Bytes(), fmt.Sprintf(response, true, true, `["`+regionID+`"]`, "normal", "null"))

	regions.ids = nil
	assertConfigJSON(t, get(http.StatusOK).Body.Bytes(), fmt.Sprintf(response, false, false, "[]", "read_only", `"service.read_only"`))

	regions.ids, regions.err = []value.ID{id}, errors.New("internal lookup failure")
	failure := get(http.StatusServiceUnavailable)
	requestID := failure.Header().Get("X-Request-ID")
	if !value.ParseID(requestID).Valid {
		t.Fatal("missing request identifier")
	}
	assertConfigJSON(t, failure.Body.Bytes(), fmt.Sprintf(`{"error":{
		"code":"PROVIDER_UNAVAILABLE","message_key":"errors.provider_unavailable",
		"request_id":%q,"field_errors":[],"retry_after_seconds":null
	}}`, requestID))
}
