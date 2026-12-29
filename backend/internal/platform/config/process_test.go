package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadConfig(t *testing.T) {
	const databaseURL = "postgres://demo@db/animal_sos"
	const workerURL = "http://worker:8080/readyz"

	for _, tt := range []struct {
		name        string
		service     Role
		environment string
		databaseURL string
		workerURL   string
		wantError   string
	}{
		{name: "api", service: API, environment: "dev", databaseURL: databaseURL, workerURL: workerURL},
		{name: "worker", service: Worker, environment: "dev", databaseURL: databaseURL},
		{name: "missing environment", service: API, wantError: "APP_ENV must be dev, staging or prod"},
		{name: "production", service: API, environment: "prod", databaseURL: databaseURL, workerURL: workerURL},
		{name: "staging", service: Worker, environment: "staging", databaseURL: databaseURL},
		{name: "missing database", service: Worker, environment: "dev", wantError: "DATABASE_URL is required"},
		{name: "missing worker", service: API, environment: "dev", databaseURL: databaseURL, wantError: "WORKER_READY_URL must be an HTTP readiness endpoint"},
		{name: "worker credentials", service: API, environment: "dev", databaseURL: databaseURL, workerURL: "http://demo:demo@worker:8080/readyz", wantError: "WORKER_READY_URL must be an HTTP readiness endpoint"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL_FILE", "")
			t.Setenv("APP_ENV", tt.environment)
			t.Setenv("DATABASE_URL", tt.databaseURL)
			t.Setenv("WORKER_READY_URL", tt.workerURL)
			t.Setenv("URGENT_NO_RESPONSE_MINUTES", "")
			t.Setenv("STANDARD_NO_RESPONSE_MINUTES", "")

			cfg, err := loadBase(tt.service)
			if tt.wantError != "" {
				if err == nil || err.Error() != tt.wantError {
					t.Fatalf("expected %q", tt.wantError)
				}
				return
			}
			if err != nil || cfg.DatabaseURL != tt.databaseURL || cfg.WorkerReadyURL != tt.workerURL {
				t.Fatal("valid configuration was not loaded")
			}
		})
	}
}

func TestPilotPoolCap(t *testing.T) {
	t.Setenv("DATABASE_URL_FILE", "")
	t.Setenv("DATABASE_URL", "postgres://demo@db/animal_sos")
	t.Setenv("APP_ENV", "dev")
	t.Setenv("WORKER_READY_URL", "http://worker:8080/readyz")
	for _, value := range []string{"", "-1", "0", "large", "2147483648"} {
		t.Setenv("API_DB_POOL_CAP", value)
		if _, err := loadBase(API); err == nil {
			t.Fatal("invalid database cap accepted")
		}
	}
	t.Setenv("API_DB_POOL_CAP", "4")
	if cfg, err := loadBase(API); err != nil || cfg.APIPoolCap != 4 {
		t.Fatal("API concurrency cap missing")
	}
	if cfg, err := loadBase(Worker); err != nil || cfg.APIPoolCap != 0 {
		t.Fatal("worker inherited API cap")
	}
}

func TestResponseThresholds(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	t.Setenv("DATABASE_URL_FILE", "")
	t.Setenv("DATABASE_URL", "postgres://demo@db/animal_sos")
	t.Setenv("WORKER_READY_URL", "http://worker:8080/readyz")
	for _, service := range []Role{API, Worker} {
		t.Run(string(service), func(t *testing.T) {
			for _, tt := range []struct {
				urgent, standard string
				want             ResponseThresholds
			}{
				{"", "", ResponseThresholds{Urgent: 15 * time.Minute, Standard: time.Hour}},
				{"19", "71", ResponseThresholds{Urgent: 19 * time.Minute, Standard: 71 * time.Minute}},
				{"1", "1440", ResponseThresholds{Urgent: time.Minute, Standard: 24 * time.Hour}},
				{"17", "17", ResponseThresholds{Urgent: 17 * time.Minute, Standard: 17 * time.Minute}},
			} {
				t.Setenv("URGENT_NO_RESPONSE_MINUTES", tt.urgent)
				t.Setenv("STANDARD_NO_RESPONSE_MINUTES", tt.standard)
				cfg, err := loadBase(service)
				if err != nil || cfg.ResponseThresholds != tt.want {
					t.Fatalf("thresholds = %+v, error = %v, want %+v", cfg.ResponseThresholds, err, tt.want)
				}
			}
			for _, tt := range []struct{ urgent, standard string }{
				{"18", "17"}, {"0", ""}, {"1441", ""}, {"60s", ""}, {"99999999999999999999", ""},
				{"", "0"}, {"", "1441"}, {"", "60s"},
			} {
				t.Setenv("URGENT_NO_RESPONSE_MINUTES", tt.urgent)
				t.Setenv("STANDARD_NO_RESPONSE_MINUTES", tt.standard)
				if _, err := loadBase(service); err == nil {
					t.Fatalf("accepted invalid thresholds %q and %q", tt.urgent, tt.standard)
				}
			}
		})
	}
	t.Setenv("MEDIA_STORAGE_MODE", "local")
	t.Setenv("URGENT_NO_RESPONSE_MINUTES", "invalid")
	if cfg, err := loadBase(MediaWorker); err != nil || cfg.ResponseThresholds != (ResponseThresholds{}) {
		t.Fatal("media worker must not read case response thresholds")
	}
}

func TestDeploymentBoundary(t *testing.T) {
	const dsn = "postgres://demo.invalid/animalsos"
	file := filepath.Join(t.TempDir(), "dsn")
	if err := os.WriteFile(file, []byte(dsn+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL_FILE", file)
	t.Setenv("DATABASE_URL", "")
	t.Setenv("WORKER_READY_URL", "http://worker:8080/readyz")
	for _, env := range []string{"staging", "prod"} {
		t.Run(env, func(t *testing.T) {
			t.Setenv("APP_ENV", env)
			t.Setenv("SMTP_MODE", "off")
			t.Setenv("SMTP_PASSWORD_FILE", filepath.Join(t.TempDir(), "absent"))
			t.Setenv("TRUSTED_PROXY_IPS", "192.0.2.5, 2001:db8::1")
			cfg, err := loadBase(API)
			if err != nil || cfg.DatabaseURL != dsn || len(cfg.TrustedProxyIPs) != 2 {
				t.Fatal("failed to load deployment config", err)
			}
			for _, tc := range []struct {
				name, value string
				service     Role
			}{
				{"DATABASE_URL", dsn, Worker}, {"TRUSTED_PROXY_IPS", "0.0.0.0/0", API}, {"SMTP_MODE", "mailpit", API},
				{"PUSH_MODE", "recording", Worker}, {"MEDIA_STORAGE_MODE", "local", API}, {"MEDIA_STORAGE_MODE", "local", MediaWorker},
			} {
				t.Run(tc.name+string(tc.service), func(t *testing.T) {
					t.Setenv(tc.name, tc.value)
					if _, err := loadBase(tc.service); err == nil || strings.Contains(err.Error(), dsn) {
						t.Fatal("unsafe config result")
					}
				})
			}
			t.Setenv("AUTH_TERMS_VERSION", "DEMO-terms-v1")
			if _, err := readIdentityVersion("AUTH_TERMS_VERSION"); err == nil {
				t.Fatal("demo terms accepted")
			}
		})
	}
}

func TestWorkerOnlyNeedsEnabledCredentials(t *testing.T) {
	t.Setenv("DATABASE_URL_FILE", "")
	t.Setenv("DATABASE_URL", "postgres://demo@db/animal_sos")
	t.Setenv("APP_ENV", "dev")
	t.Setenv("DELETION_JOURNAL_KEY_FILE", "")
	t.Setenv("DELETION_JOURNAL_KEY", strings.Repeat("01", 32))
	t.Setenv("PUSH_DEVICE_KEY_FILE", "")
	t.Setenv("PUSH_DEVICE_KEY", "")
	t.Setenv("PUSH_MODE", "fcm")
	t.Setenv("WORKER_DELIVERY_ENABLED", "false")
	if _, err := Load(Worker); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKER_DELIVERY_ENABLED", "true")
	if _, err := Load(Worker); err == nil || !strings.Contains(err.Error(), "PUSH_DEVICE_KEY") {
		t.Fatal("missing device key accepted")
	}
	t.Setenv("WORKER_DELIVERY_ENABLED", "false")
	t.Setenv("DELETION_RECOVERY_MODE", "true")
	t.Setenv("SMTP_MODE", "off")
	if _, err := LoadRecovery(); err == nil {
		t.Fatal("recovery allowed with push")
	}
	t.Setenv("PUSH_MODE", "off")
	if _, err := LoadRecovery(); err != nil {
		t.Fatal(err)
	}
}

func TestAccessKeyIsolation(t *testing.T) {
	t.Setenv("STAFF_ADMIN_ORIGIN", "https://staff.example.invalid")
	for _, k := range []string{"AUTH_TERMS_VERSION", "AUTH_PRIVACY_VERSION", "CASE_UGC_RULES_VERSION"} {
		t.Setenv(k, "v1")
	}
	for k, v := range map[string]string{"AUTH_OTP_KEY": "01", "AUTH_REPLAY_KEY": "02", "STAFF_AUTH_KEY": "03", "CASE_CREATE_KEY": "04", "MEDIA_REQUEST_KEY": "04"} {
		t.Setenv(k+"_FILE", "")
		t.Setenv(k, strings.Repeat(v, 32))
	}
	device := [32]byte{5}
	if _, err := readAccess("prod", false, device); err != nil {
		t.Fatal(err)
	}
	if _, err := readAccess("prod", true, device); err == nil {
		t.Fatal("reused media key accepted")
	}
	for i := range device {
		device[i] = 1
	}
	if _, err := readAccess("prod", false, device); err == nil {
		t.Fatal("reused device key accepted")
	}
}
