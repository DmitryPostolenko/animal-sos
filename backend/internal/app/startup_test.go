package app

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
	"github.com/gin-gonic/gin"
)

func TestAPIRoutes(t *testing.T) {
	documented := readMap(t).routes
	gin.SetMode(gin.TestMode)
	t.Setenv("APP_ENV", "dev")
	t.Setenv("DATABASE_URL_FILE", "")
	t.Setenv("DATABASE_URL", "postgres://demo@db/animal_sos")
	t.Setenv("MEDIA_STORAGE_MODE", "off")
	t.Setenv("WORKER_READY_URL", "http://worker:8080/readyz")
	t.Setenv("STAFF_ADMIN_ORIGIN", "http://localhost:13000")
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DELETION_JOURNAL_DIR", dir)
	for i, name := range []string{"DELETION_JOURNAL_KEY", "PUSH_DEVICE_KEY", "AUTH_OTP_KEY", "AUTH_REPLAY_KEY", "STAFF_AUTH_KEY", "CASE_CREATE_KEY"} {
		t.Setenv(name+"_FILE", "")
		t.Setenv(name, fmt.Sprintf("%064x", i+1))
	}
	for _, name := range []string{"AUTH_TERMS_VERSION", "AUTH_PRIVACY_VERSION", "CASE_UGC_RULES_VERSION"} {
		t.Setenv(name, "DEMO")
	}
	for _, enabled := range []bool{false, true} {
		t.Setenv("REPORTS_ENABLED", fmt.Sprint(enabled))
		cfg, err := config.Load(config.API)
		if err != nil {
			t.Fatal(err)
		}
		for _, mediaEnabled := range []bool{false, true} {
			if mediaEnabled {
				cfg.Access.MediaKey = [32]byte{7}
				cfg.Storage = config.Storage{Mode: "local", Root: t.TempDir(), UploadBase: "https://storage.invalid", SigningKey: [32]byte{8}}
			}
			p := &process{cfg: cfg, router: gin.New()}
			if err := configureAPI(t.Context(), p); err != nil {
				t.Fatal(err)
			}
			expected := make(map[string]bool)
			for route, owner := range documented {
				if !mediaEnabled && (owner == "media" || owner == "staff" && routeUsesMediaStore(route)) {
					continue
				}
				expected[route] = true
			}
			for _, route := range p.router.Routes() {
				pattern, ok := strings.CutPrefix(route.Path, "/api/v1/")
				key := route.Method + " /" + pattern
				if !ok || !expected[key] {
					t.Errorf("unmapped or disabled route %s %s", route.Method, route.Path)
				}
				delete(expected, key)
			}
			for key := range expected {
				t.Errorf("reports=%t media=%t missing %s", enabled, mediaEnabled, key)
			}
		}
	}
}

func routeUsesMediaStore(route string) bool {
	return route == "POST /admin/media/:id/access" || route == "GET /admin/media/:id/stream"
}

func TestDeliveryOptOut(t *testing.T) {
	t.Setenv("PUSH_DEVICE_KEY_FILE", "")
	t.Setenv("PUSH_DEVICE_KEY", "")
	for _, tc := range []struct {
		delivery bool
		push     string
		jobs     int
	}{
		{false, "fcm", 0}, {true, "off", 1},
	} {
		p := &process{cfg: config.Settings{DeliveryEnabled: tc.delivery, PushMode: tc.push}}
		if err := configureDelivery(t.Context(), p); err != nil || len(p.jobs) != tc.jobs {
			t.Fatalf("delivery=%t push=%s jobs=%d err=%v", tc.delivery, tc.push, len(p.jobs), err)
		}
	}
}

func TestRecoveryPrecludesServing(t *testing.T) {
	t.Setenv("DELETION_RECOVERY_MODE", "true")
	for _, kind := range []config.Role{config.API, config.Worker, config.MediaWorker} {
		err := start(t.Context(), kind, nil, nil)
		if err == nil || err.Error() != "serving is disabled during journal recovery" {
			t.Fatal("recovery guard failed for", kind)
		}
	}
}
