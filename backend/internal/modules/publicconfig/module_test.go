package publicconfig

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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

func TestConfigReadsCurrentCoverage(t *testing.T) {
	regions := &regionSource{}
	router := gin.New()
	Register(router, regions, Config{
		AllowReports: true, AllowMedia: true,
		TermsVersion: "terms", PrivacyVersion: "privacy", UGCRulesVersion: "rules",
	})
	get := func(want int) []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/config", nil))
		if rec.Code != want || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("GET /config: status %d, cache policy %q", rec.Code, rec.Header().Get("Cache-Control"))
		}
		return rec.Body.Bytes()
	}

	id := value.ParseID("11111111-1111-4111-8111-111111111111")
	regions.ids = []value.ID{id}
	var cfg struct {
		Mode    string          `json:"service_mode"`
		Message json.RawMessage `json:"service_message_key"`
		IDs     []value.ID      `json:"enabled_region_ids"`
	}
	if err := json.Unmarshal(get(http.StatusOK), &cfg); err != nil || cfg.Mode != "normal" ||
		string(cfg.Message) != "null" || len(cfg.IDs) != 1 || cfg.IDs[0] != id {
		t.Fatal("expected active region and explicit null service message", err)
	}

	regions.ids = nil
	if err := json.Unmarshal(get(http.StatusOK), &cfg); err != nil || cfg.Mode != "read_only" ||
		string(cfg.Message) != `"service.read_only"` || cfg.IDs == nil || len(cfg.IDs) != 0 {
		t.Fatal("expected read-only response with an empty array after coverage loss", err)
	}

	regions.ids, regions.err = []value.ID{id}, errors.New("internal lookup failure")
	body := get(http.StatusServiceUnavailable)
	if !bytes.Contains(body, []byte("PROVIDER_UNAVAILABLE")) || bytes.Contains(body, []byte(regions.err.Error())) || bytes.Contains(body, []byte(id.String())) {
		t.Fatal("expected a public error without partial regions or internal details")
	}
}
