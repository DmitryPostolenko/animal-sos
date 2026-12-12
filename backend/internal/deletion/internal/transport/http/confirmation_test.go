package transport

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/gin-gonic/gin"
)

func TestDeletionConfirmationContract(t *testing.T) {
	const valid = `{"challenge_id":"8405f400-a659-475c-815e-136f19dc0f7a","code":"000012","confirm":true}`
	for _, tt := range []struct {
		name string
		body string
		want bool
	}{
		{"valid explicit approval", valid, true},
		{"duplicate approval", strings.Replace(valid, `"confirm":true`, `"confirm":true,"con\u0066irm":false`, 1), false},
		{"approval as string", strings.Replace(valid, "true", `"true"`, 1), false},
		{"declined", strings.Replace(valid, "true", "false", 1), false},
		{"trailing object", valid + "{}", false},
		{"numeric code", strings.Replace(valid, `"000012"`, "123456", 1), false},
		{"short code", strings.Replace(valid, "000012", "12", 1), false},
		{"extra identity", strings.Replace(valid, "{", `{"email":"demo@example.invalid",`, 1), false},
		{"missing approval", strings.Replace(valid, `,"confirm":true`, "", 1), false},
		{"oversized", strings.Repeat(" ", 4100) + valid, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/account-deletion/request", strings.NewReader(tt.body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			id, code, err := ReadDeletionConfirmation(ctx)
			if tt.want {
				if err != nil || !id.Valid || code != "000012" {
					t.Fatal("explicit, well-formed confirmation was rejected")
				}
			} else if err != contract.ErrInvalid {
				t.Fatal("invalid confirmation was accepted")
			}
		})
	}
}
