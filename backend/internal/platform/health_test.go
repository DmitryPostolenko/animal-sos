package platform

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestHealthRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	check := func(ok bool) readinessCheck {
		return func(context.Context) bool { return ok }
	}
	for _, tt := range []struct {
		name     string
		route    string
		database readinessCheck
		worker   readinessCheck
		wantCode int
		wantBody map[string]string
	}{
		{
			name: "liveness skips dependencies", route: "/healthz",
			wantCode: http.StatusOK, wantBody: map[string]string{"status": "ok"},
		},
		{
			name: "api ready", route: "/readyz", database: check(true), worker: check(true),
			wantCode: http.StatusOK, wantBody: map[string]string{"status": "ready", "database": "ready", "worker": "ready"},
		},
		{
			name: "worker unavailable", route: "/readyz", database: check(true), worker: check(false),
			wantCode: http.StatusServiceUnavailable, wantBody: map[string]string{"status": "unavailable", "database": "ready", "worker": "unavailable"},
		},
		{
			name: "api database unavailable", route: "/readyz", database: check(false), worker: check(true),
			wantCode: http.StatusServiceUnavailable, wantBody: map[string]string{"status": "unavailable", "database": "unavailable", "worker": "ready"},
		},
		{
			name: "worker ready", route: "/readyz", database: check(true),
			wantCode: http.StatusOK, wantBody: map[string]string{"status": "ready", "database": "ready"},
		},
		{
			name: "worker database unavailable", route: "/readyz", database: check(false),
			wantCode: http.StatusServiceUnavailable, wantBody: map[string]string{"status": "unavailable", "database": "unavailable"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			router := healthRouter(logger, tt.database, tt.worker)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tt.route, nil))
			if response.Code != tt.wantCode {
				t.Fatalf("status code = %d, want %d", response.Code, tt.wantCode)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if len(body) != len(tt.wantBody) {
				t.Fatalf("response = %v, want %v", body, tt.wantBody)
			}
			for key, want := range tt.wantBody {
				if body[key] != want {
					t.Fatalf("response = %v, want %v", body, tt.wantBody)
				}
			}
		})
	}
}

func TestHTTPReadiness(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ready", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/unavailable", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/ready", http.StatusTemporaryRedirect)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := readinessClient(time.Second)
	defer client.CloseIdleConnections()
	for _, tt := range []struct {
		path string
		want bool
	}{
		{"/ready", true},
		{"/unavailable", false},
		{"/redirect", false},
	} {
		t.Run(tt.path, func(t *testing.T) {
			if got := httpReady(t.Context(), client, server.URL+tt.path); got != tt.want {
				t.Fatalf("httpReady = %t, want %t", got, tt.want)
			}
		})
	}
}
