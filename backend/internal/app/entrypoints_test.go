package app

import (
	"bytes"
	"strings"
	"testing"
)

func TestBootstrapRejectsInvalidArgumentsBeforeOpeningDatabase(t *testing.T) {
	for _, args := range [][]string{nil, {"--unknown"}, {"--email", "owner@example.invalid", "extra"}} {
		var out, diagnostic bytes.Buffer
		if RunAdminBootstrap(args, &out, &diagnostic) != 1 || out.Len() != 0 || !strings.HasPrefix(diagnostic.String(), "Usage:") {
			t.Error("expected usage error")
		}
	}
}

func TestMediaListenerRequiresDevBeforeInitialization(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	var diagnostic bytes.Buffer
	if RunMediaUpload([]string{"init"}, &diagnostic) != 1 || !strings.Contains(diagnostic.String(), "APP_ENV=dev") {
		t.Error("missing environment guard")
	}
}
