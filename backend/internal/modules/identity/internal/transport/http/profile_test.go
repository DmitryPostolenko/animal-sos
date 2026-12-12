package transport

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
		{name: "trimmed Unicode name", body: `{"display_name":"  Tést 🐾  "}`, wantName: "Tést 🐾", ok: true},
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
		{name: "name too long", body: `{"display_name":"` + strings.Repeat("É", 81) + `"}`},
		{name: "trailing value", body: `{"locale":"en"} {}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(tt.body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			patch, ok := readProfilePatch(ctx)
			if ok != tt.ok || !matches(patch.DisplayName, tt.wantName) || !matches(patch.Locale, tt.wantLocale) {
				t.Fatal("unexpected profile validation result")
			}
		})
	}
}

func matches(got *string, want string) bool {
	if want == "" {
		return got == nil
	}
	return got != nil && *got == want
}
