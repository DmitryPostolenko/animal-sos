package transport

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalMediaRoutes(t *testing.T) {
	h := (Gateway{}).Handler()
	for _, tc := range []struct {
		method, path string
		health       bool
	}{
		{"GET", "/healthz", true},
		{"GET", "/download/invalid", false},
		{"PUT", "/upload/invalid", false},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if tc.health {
			if w.Code != http.StatusNoContent || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("probe unavailable", w.Code)
			}
		} else if w.Code != http.StatusForbidden {
			t.Fatal("invalid ticket did not fail closed", w.Code)
		}
	}
}
