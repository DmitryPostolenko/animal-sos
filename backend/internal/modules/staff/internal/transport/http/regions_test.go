package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/gin-gonic/gin"
)

func TestRegionPolygonInput(t *testing.T) {
	for _, create := range []bool{true, false} {
		read := func(polygon string) (application.RegionCommand, bool) {
			body := `{"reason":"DEMO"`
			if create {
				body += `,"name":"DEMO","enabled":true,"timezone":"UTC","operator_hours":[],"locale":"en"`
			}
			if polygon != "" {
				body += `,"polygon":` + polygon
			} else if !create {
				body += `,"enabled":false`
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body+"}"))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Params = gin.Params{{Key: "id", Value: "11111111-1111-4111-8111-111111111111"}}
			return readRegionCommand(c, create)
		}
		if cmd, ok := read(""); ok == create || cmd.Polygon != nil {
			t.Fatal("a missing polygon is valid only for a partial update")
		}
		for _, raw := range []string{
			`null`, `[[null]]`, `[[{"lat":0}]]`, `[[{"lat":0,"Lon":0}]]`,
			`[[{"lat":0,"lon":1,"lon":2}]]`, `[[{"lat":0,"lon":null}]]`,
			`[[{"lat":0,"lon":2,"other":0}]]`, `[[{"lat":0,"lon":-181}]]`,
		} {
			if _, ok := read(raw); ok {
				t.Fatal("invalid polygon coordinate accepted before authorization")
			}
		}
		const ring = `[{"lat":1,"lon":2},{"lat":1,"lon":3},{"lat":2,"lon":2},{"lat":1,"lon":2}]`
		cmd, ok := read(`[` + ring + `]`)
		if !ok || cmd.Polygon == nil {
			t.Fatal("valid polygon rejected")
		}
		encoded, err := json.Marshal(cmd.Polygon)
		if err != nil || string(encoded) != "["+ring+"]" {
			t.Fatal("staff digest polygon bytes changed")
		}
		// Ring shape still belongs to the authorized geo command, not HTTP.
		for _, raw := range []string{"[]", "[null]", "[[]]"} {
			cmd, ok := read(raw)
			encoded, err := json.Marshal(cmd.Polygon)
			if !ok || err != nil || string(encoded) != raw {
				t.Fatal("shape validation moved before authorization or changed replay bytes")
			}
		}
	}
}
