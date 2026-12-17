package transport

import (
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/infrastructure/authkey"
	"github.com/gin-gonic/gin"
)

const policyCreateFixture = `"name":"DEMO Region","enabled":true,"timezone":"UTC","operator_hours":[],"locale":"en","polygon":[[{"lat":1,"lon":2},{"lat":1,"lon":3},{"lat":2,"lon":2},{"lat":1,"lon":2}]]`

func policyRequest(t *testing.T, create bool, fields string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	body, method := fields, http.MethodPatch
	if create {
		body, method = ","+policyCreateFixture+fields, http.MethodPost
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequestWithContext(t.Context(), method, "/", strings.NewReader(`{"reason":"DEMO region policy"`+body+"}"))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Idempotency-Key", "demo-region-policy-fixture")
	c.Params = gin.Params{{Key: "id", Value: "11111111-1111-4111-8111-111111111111"}}
	return c, rec
}

func TestRegionPolicyLegacyDigest(t *testing.T) {
	keys, err := authkey.New([32]byte{13, 9})
	if err != nil {
		t.Fatal(err)
	}
	handler := shared{Access: application.Access{Digest: keys.Digest}}
	for _, tc := range []struct {
		name   string
		create bool
		fields string
		grid   *int
		radius *int
		digest string
	}{
		{"create defaults omitted", true, "", new(500), new(50000), "0d0216950a78bd09046f4cc136f795afca33b0afb502754239e6de88a24780b8"},
		{"create defaults explicit", true, `,"public_grid_m":500,"responder_radius_max_m":50000`, new(500), new(50000), "0d0216950a78bd09046f4cc136f795afca33b0afb502754239e6de88a24780b8"},
		{"unrelated patch omits both", false, `,"enabled":false`, nil, nil, "cebd3378592ff2186e8bb1a89fa64fe62824545b909e0e09ce12b021ca43763a"},
		{"patch explicitly sets grid", false, `,"enabled":false,"public_grid_m":500`, new(500), nil, "e7bf7f6bb315ef496180cde95daf003cf8b8bf8ed364e1bd16c08a67417c5cb0"},
		{"patch explicitly sets radius", false, `,"enabled":false,"responder_radius_max_m":50000`, nil, new(50000), "c3ee09e37c60e400e8b7e31c9a704d3e9544a5f85ae13c80f62a684b137c0da0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := policyRequest(t, tc.create, tc.fields)
			cmd, ok := readRegionCommand(ctx, tc.create)
			if !ok || !samePolicyInt(cmd.PublicGridM, tc.grid) || !samePolicyInt(cmd.ResponderRadiusMaxM, tc.radius) {
				t.Fatal("request changed the presence or value of its policy fields")
			}
			operation := "update_region"
			if tc.create {
				operation = "create_region"
			}
			request, err := handler.newDirectoryRequest(ctx, operation, cmd.ID, regionCommand(cmd))
			if err != nil {
				t.Fatal(err)
			}
			if got := hex.EncodeToString(request.CommandDigest); got != tc.digest {
				t.Fatalf("Staff request no longer matches the legacy digest: %s", got)
			}
		})
	}
}

func samePolicyInt(got, want *int) bool {
	return got == want || got != nil && want != nil && *got == *want
}

func TestRegionPolicyRangeAndEarlyErrors(t *testing.T) {
	for _, tc := range []struct {
		field  string
		value  int
		accept bool
	}{
		{"public_grid_m", 249, false}, {"public_grid_m", 250, true},
		{"public_grid_m", 5000, true}, {"public_grid_m", 5001, false},
		{"responder_radius_max_m", 999, false}, {"responder_radius_max_m", 1000, true},
		{"responder_radius_max_m", 50000, true}, {"responder_radius_max_m", 50001, false},
	} {
		for _, create := range []bool{false, true} {
			ctx, _ := policyRequest(t, create, fmt.Sprintf(",%q:%d", tc.field, tc.value))
			if _, accepted := readRegionCommand(ctx, create); accepted != tc.accept {
				t.Errorf("%s %d create=%t: accepted=%t want %t", tc.field, tc.value, create, accepted, tc.accept)
			}
		}
	}

	// With a valid request key and no directory work or credentials, these
	// requests must return a validation error without entering Staff auth.
	for _, fields := range []string{"", `,"public_grid_m":null`, `,"responder_radius_max_m":null`, `,"public_grid_m":249`, `,"responder_radius_max_m":50001`} {
		ctx, rec := policyRequest(t, false, fields)
		(directoryHandler{}).changeRegion(false)(ctx)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "VALIDATION_FAILED") {
			t.Errorf("patch %s: got %d, want early validation error", fields, rec.Code)
		}
	}
}
