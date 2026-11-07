package identity

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestReadProfilePatch(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		wantName   string
		wantLocale string
		ok         bool
	}{
		{name: "trimmed Unicode name", body: `{"display_name":"  Демо 🐾  "}`, wantName: "Демо 🐾", ok: true},
		{name: "locale only", body: `{"locale":"bg-BG"}`, wantLocale: "bg-BG", ok: true},
		{name: "empty object", body: `{}`},
		{name: "non-object", body: `[]`},
		{name: "unknown grant", body: `{"roles":["responder"]}`},
		{name: "duplicate escaped member", body: `{"locale":"en","\u006cocale":"bg"}`},
		{name: "member case", body: `{"Display_Name":"demo"}`},
		{name: "explicit null", body: `{"display_name":null}`},
		{name: "bad locale", body: `{"locale":"bg_BG"}`},
		{name: "control in name", body: `{"display_name":"demo\u0085"}`},
		{name: "blank name", body: `{"display_name":"  "}`},
		{name: "name too long", body: `{"display_name":"` + strings.Repeat("Ж", 81) + `"}`},
		{name: "trailing value", body: `{"locale":"en"} {}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(tt.body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			patch, ok := readProfilePatch(ctx)
			if ok != tt.ok || patch.DisplayName.String != tt.wantName || patch.Locale.String != tt.wantLocale ||
				patch.DisplayName.Valid != (tt.wantName != "") || patch.Locale.Valid != (tt.wantLocale != "") {
				t.Fatal("unexpected profile validation result")
			}
		})
	}
}

func TestNormalizeEmail(t *testing.T) {
	if email, ok := NormalizeEmail("  DEMO@Example.Invalid "); !ok || email != "demo@example.invalid" {
		t.Fatal("expected a normalized mailbox")
	}
	for _, address := range []string{
		"DEMO <demo@example.invalid>",
		"demo@example.invalid, other@example.invalid",
		"demo@example.invalid\r\n",
	} {
		if _, ok := NormalizeEmail(address); ok {
			t.Fatal("unexpectedly accepted an address with extra mail syntax")
		}
	}
}
