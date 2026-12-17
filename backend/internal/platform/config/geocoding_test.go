package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGeocodingOptIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test-credential")
	if err := os.WriteFile(path, []byte("DEMO-test-credential\n"), 0600); err != nil {
		t.Fatal(err)
	}
	badPath := filepath.Join(t.TempDir(), "malformed-credential")
	if err := os.WriteFile(badPath, []byte("DEMO bad credential\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, enabled, authorized, key, file, want string
		wantError                                  bool
	}{
		{name: "unset ignores secret", file: path},
		{name: "off ignores missing secret file", enabled: "false", file: "does-not-exist"},
		{name: "invalid switch", enabled: "yes", wantError: true},
		{name: "no proxy approval", enabled: "true", key: "DEMO-test-credential", wantError: true},
		{name: "no credential", enabled: "true", authorized: "true", wantError: true},
		{name: "authorized inline rejected", enabled: "true", authorized: "true", key: "DEMO-inline", wantError: true},
		{name: "inline rejected even with a file", enabled: "true", authorized: "true", key: "DEMO-other", file: path, wantError: true},
		{name: "malformed file credential", enabled: "true", authorized: "true", file: badPath, wantError: true},
		{name: "authorized file secret", enabled: "true", authorized: "true", file: path, want: "DEMO-test-credential"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GEOCODING_ENABLED", tc.enabled)
			t.Setenv("MAPTILER_GEOCODING_AUTHORIZED", tc.authorized)
			t.Setenv("MAPTILER_GEOCODING_KEY", tc.key)
			t.Setenv("MAPTILER_GEOCODING_KEY_FILE", tc.file)
			var cfg Settings
			if err := cfg.geocodingSettings(); (err != nil) != tc.wantError || cfg.MapTilerGeocodingKey != tc.want {
				t.Fatal("unexpected Geo opt-in result")
			}
		})
	}
}
