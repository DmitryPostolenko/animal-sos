package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"regexp"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
	"github.com/gin-gonic/gin"
)

func TestProblem(t *testing.T) {
	for _, tc := range []struct {
		seconds int
		header  string
		body    any
	}{{0, "", nil}, {-1, "", nil}, {12, "12", float64(12)}} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		Problem(c, 429, "TRY_LATER", tc.seconds)
		response := w.Result()
		defer response.Body.Close()
		id := response.Header.Get("X-Request-ID")
		if id != requestmeta.ID(c) || !regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$").MatchString(id) {
			t.Fatal("inconsistent request ID")
		}
		var got map[string]any
		want := map[string]any{"error": map[string]any{"code": "TRY_LATER", "message_key": "errors.try_later", "request_id": id, "field_errors": []any{}, "retry_after_seconds": tc.body}}
		if w.Code != 429 || w.Header().Get("Retry-After") != tc.header || json.Unmarshal(w.Body.Bytes(), &got) != nil || !reflect.DeepEqual(want, got) {
			t.Fatal("unexpected error response", got)
		}
	}
}
