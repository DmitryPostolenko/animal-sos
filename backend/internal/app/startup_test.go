package app

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAPIRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("APP_ENV", "dev")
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
		p := &process{cfg: config{environment: "dev", mediaMode: "off", reportsEnabled: enabled}, router: gin.New()}
		if err := configureAPI(t.Context(), p); err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, route := range p.router.Routes() {
			got[route.Method+" "+route.Path] = true
		}
		for _, route := range []string{
			"GET /cases", "POST /cases", "GET /cases/possible-duplicates", "GET /cases/:id", "PATCH /cases/:id",
			"GET /cases/:id/events", "GET /me/cases", "GET /responder/cases",
			"POST /cases/:id/follow", "DELETE /cases/:id/follow", "POST /cases/:id/observations",
			"POST /cases/:id/claim", "POST /cases/:id/release", "POST /cases/:id/progress",
			"POST /cases/:id/complete", "POST /cases/:id/cancel", "POST /cases/:id/reopen-request",
			"GET /cases/:id/messages", "POST /cases/:id/messages", "POST /blocks", "DELETE /blocks/:user_id",
			"POST /devices", "DELETE /devices/:id", "GET /notifications", "GET /notifications/:id", "POST /notifications/:id/read",
		} {
			method, path, _ := strings.Cut(route, " ")
			if !got[method+" /api/v1"+path] {
				t.Errorf("reports enabled %t, missing %s", enabled, route)
			}
		}
	}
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
		p := &process{cfg: config{deliveryEnabled: tc.delivery, pushMode: tc.push}}
		if err := configureDelivery(t.Context(), p); err != nil || len(p.jobs) != tc.jobs {
			t.Fatalf("delivery=%t push=%s jobs=%d err=%v", tc.delivery, tc.push, len(p.jobs), err)
		}
	}
}

func TestRecoveryPrecludesServing(t *testing.T) {
	t.Setenv("DELETION_RECOVERY_MODE", "true")
	for _, kind := range []role{API, Worker, MediaWorker} {
		err := start(t.Context(), kind, nil, nil)
		if err == nil || err.Error() != "serving is disabled during journal recovery" {
			t.Fatal("recovery guard failed for", kind)
		}
	}
}
