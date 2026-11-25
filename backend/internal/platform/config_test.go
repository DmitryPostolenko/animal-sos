package platform

import (
	"testing"
	"time"
)

func TestLoadConfig(t *testing.T) {
	const databaseURL = "postgres://demo@db/animal_sos"
	const workerURL = "http://worker:8080/readyz"

	for _, tt := range []struct {
		name        string
		service     Service
		environment string
		databaseURL string
		workerURL   string
		wantError   string
	}{
		{name: "api", service: API, environment: "dev", databaseURL: databaseURL, workerURL: workerURL},
		{name: "worker", service: Worker, environment: "dev", databaseURL: databaseURL},
		{name: "missing environment", service: API, wantError: "APP_ENV must be dev"},
		{name: "production", service: API, environment: "prod", databaseURL: databaseURL, workerURL: workerURL, wantError: "APP_ENV must be dev"},
		{name: "staging", service: Worker, environment: "staging", databaseURL: databaseURL, wantError: "APP_ENV must be dev"},
		{name: "missing database", service: Worker, environment: "dev", wantError: "DATABASE_URL is required"},
		{name: "missing worker", service: API, environment: "dev", databaseURL: databaseURL, wantError: "WORKER_READY_URL must be an HTTP readiness endpoint"},
		{name: "worker credentials", service: API, environment: "dev", databaseURL: databaseURL, workerURL: "http://demo:demo@worker:8080/readyz", wantError: "WORKER_READY_URL must be an HTTP readiness endpoint"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_ENV", tt.environment)
			t.Setenv("DATABASE_URL", tt.databaseURL)
			t.Setenv("WORKER_READY_URL", tt.workerURL)
			t.Setenv("URGENT_NO_RESPONSE_MINUTES", "")
			t.Setenv("STANDARD_NO_RESPONSE_MINUTES", "")

			cfg, err := loadConfig(tt.service)
			if tt.wantError != "" {
				if err == nil || err.Error() != tt.wantError {
					t.Fatalf("expected %q", tt.wantError)
				}
				return
			}
			if err != nil || cfg.databaseURL != tt.databaseURL || cfg.workerReadyURL != tt.workerURL {
				t.Fatal("valid configuration was not loaded")
			}
		})
	}
}

func TestResponseThresholds(t *testing.T) {
	t.Setenv("URGENT_NO_RESPONSE_MINUTES", "")
	t.Setenv("STANDARD_NO_RESPONSE_MINUTES", "")
	defaults, err := loadResponseThresholds()
	if err != nil || defaults.Urgent != 15*time.Minute || defaults.Standard != time.Hour {
		t.Fatal("default operator thresholds must remain 15 and 60 minutes")
	}
	t.Setenv("URGENT_NO_RESPONSE_MINUTES", "2")
	t.Setenv("STANDARD_NO_RESPONSE_MINUTES", "17")
	custom, err := loadResponseThresholds()
	if err != nil || custom.Urgent != 2*time.Minute || custom.Standard != 17*time.Minute {
		t.Fatal("custom operator thresholds were not loaded")
	}
	t.Setenv("URGENT_NO_RESPONSE_MINUTES", "18")
	if _, err := loadResponseThresholds(); err == nil {
		t.Fatal("the urgent operator threshold exceeded the standard threshold")
	}
	for _, invalid := range []string{"0", "1441", "60s", "99999999999999999999"} {
		t.Setenv("URGENT_NO_RESPONSE_MINUTES", invalid)
		if _, err := loadResponseThresholds(); err == nil {
			t.Fatal("an invalid operator threshold was accepted")
		}
	}
}
