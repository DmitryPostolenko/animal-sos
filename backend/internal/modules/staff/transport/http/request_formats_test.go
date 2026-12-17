package transport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

// The golden digests were captured from #158 using the same normalized
// synthetic commands. They protect old idempotency receipts after a rollout.
func TestStaffDirectoryCommandEncoding(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	target := value.ParseID(id)
	caseBody := staffCaseCommand{Version: 2, Reason: "Synthetic", TargetID: id, TargetVersion: 3}
	for _, tc := range []struct {
		name, raw string
		command   any
		want      string
	}{
		{"region", `{"name":"DEMO Region","polygon":[[{"lat":1,"lon":2}]],"enabled":true,"operator_hours":[]}`, new(regionCommand), "b5d1e49d2459fd312d4c4efd831b51b04a40d79434113844cae3afbe1c346945"},
		{"contact", `{"region_id":"11111111-1111-4111-8111-111111111111","organization_name":null,"name":"Fixture","hours":[],"verified_at":"2026-01-02T03:04:05.123456789Z","reason":"Synthetic"}`, new(contactCommand), "b9ffe6acc635fedc1374095db3229e30373eab36871f8155db985602a017075e"},
		{"case", "", struct {
			Version int64
			Body    staffCaseCommand
		}{2, caseBody}, "e79c58c7662ae8fc686d5efbf3c0cf107d7805db990041dc65517edbbe36dcf6"},
		{"case-moderation", `{"action":"hide","reason":"Synthetic","version":2}`, new(moderateCaseInput), "f63365bec5e82b725ac41bb56cd948c4f1e8bb792bf0b10fad51673604edf525"},
		{"media-decision", `{"moderation_state":"blocked","sensitivity":"extreme","reason":"Synthetic"}`, new(decideMediaInput), "d3598fd9d5972ca18d359e42bd2eb9278e5f4fa0df3bebc7f5cf226cba78d009"},
		{"message-decision", `{"action":"hide","reason":"Synthetic"}`, new(moderateMessageInput), "80ea59dc05971505d73d51bf4d577d487a2b8f2cac713775e49b7d72761ab904"},
		{"account-status", `{"status":"suspended","reason":"Synthetic"}`, new(changeModerationUserStatusInput), "118f021e3bb33dc32915b22ca27efc35c8b9d50146b867055ef916d010c13942"},
		{"account-warning", `{"message_key":"moderation.safety_warning","reason":"Synthetic"}`, new(warnModerationUserInput), "cae4b2327fcbb72647d978e799aa6fab9d8d40c1dee505f4ce515e5a97bdc98d"},
		{"report-action", `{"action":"uphold","reason":"Synthetic"}`, new(reportInput), "094200c3140be6a3405f034e5582741cca28fa2cfae50519e2bb2849b6755c3f"},
		{"responder-review", `{"outcome":"approved","reason":"Synthetic","approved_capabilities":["transport"]}`, new(responderReviewCommand), "18a5c995a9f4967b535c3e2b9879ffe123db6ac4b02e1a4b8f82d4e1cc3b2b9c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.raw != "" {
				if err := json.Unmarshal([]byte(tc.raw), tc.command); err != nil {
					t.Fatal(err)
				}
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			c.Request.Header.Set("Idempotency-Key", "synthetic-replay-key")
			s := shared{Access: application.Access{Digest: func(_ string, b []byte) []byte { sum := sha256.Sum256(b); return sum[:] }}}
			request, err := s.newDirectoryRequest(c, tc.name, target, tc.command)
			if err != nil {
				t.Fatal(err)
			}
			got := hex.EncodeToString(request.CommandDigest)
			if got != tc.want {
				t.Fatal("normalized command digest changed")
			}
		})
	}
}
