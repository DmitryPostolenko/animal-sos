package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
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

func TestSafeRequestMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var log bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&log, nil))
	router := healthRouter(logger, nil, nil)
	router.POST("/cases/:id", func(c *gin.Context) { httpapi.Problem(c, 503, "PROVIDER_UNAVAILABLE", 0) })
	request := httptest.NewRequest(http.MethodPost, "/cases/DEMO-private?token=DEMO-query", strings.NewReader("DEMO-body"))
	request.Header.Set("Authorization", "DEMO-bearer")
	request.Header.Set("X-Request-ID", "DEMO-header")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if strings.Contains(log.String(), "DEMO") {
		t.Fatal("HTTP logs contain user input")
	}
	var record struct {
		ID       string `json:"request_id"`
		Route    string
		Status   int
		Duration int64 `json:"duration_us"`
	}
	var body struct {
		Error struct {
			ID string `json:"request_id"`
		}
	}
	if json.Unmarshal(log.Bytes(), &record) != nil || json.Unmarshal(response.Body.Bytes(), &body) != nil {
		t.Fatal("invalid structured output")
	}
	if record.ID == "" || record.ID != response.Header().Get("X-Request-ID") || record.ID != body.Error.ID || record.Status != 503 || record.Route != "/cases/:id" || record.Duration < 0 {
		t.Fatal("HTTP metrics and wire error do not correlate")
	}
}

func TestIPRateLimitsTrustOnlyConfiguredProxy(t *testing.T) {
	router := healthRouter(slog.New(slog.NewJSONHandler(io.Discard, nil)), nil, nil)
	if err := router.SetTrustedProxies([]string{"192.0.2.10", "192.0.2.11"}); err != nil {
		t.Fatal(err)
	}
	router.GET("/peer", func(c *gin.Context) { c.String(200, c.ClientIP()) })
	for _, tt := range []struct{ peer, forwarded, want string }{
		{"192.0.2.1:42", "203.0.113.1", "192.0.2.1"},
		{"192.0.2.10:42", "", "192.0.2.10"},
		{"192.0.2.11:42", "203.0.113.1, 192.0.2.10", "203.0.113.1"},
	} {
		request := httptest.NewRequest("GET", "/peer", nil)
		request.RemoteAddr = tt.peer
		request.Header.Set("X-Forwarded-For", tt.forwarded)
		request.Header.Set("X-Real-IP", "198.51.100.99")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Body.String() != tt.want {
			t.Fatalf("peer=%s, got %s", tt.peer, response.Body.String())
		}
	}
}
