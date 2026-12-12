package transport

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/gin-gonic/gin"
)

const createFixture = `{
	"client_request_id":"53fa110a-0000-4000-8000-000000000001",
	"animal_type":"dog",
	"situation":"injured",
	"observations":["visible_injury","near_traffic"],
	"urgency":"standard",
	"observed_at":"2026-11-06T08:30:00Z",
	"location":{"lat":0,"lon":0,"source":"manual"},
	"reporter_is_nearby":false,
	"ugc_rules_version":"demo-ugc-v1"
}`

func TestReadCreateNormalizesEquivalentCommands(t *testing.T) {
	want, _, ok := readFixture(createFixture, "application/json", "demo-create-key-1")
	if !ok {
		t.Fatal("base cmd rejected")
	}

	body := strings.NewReplacer(
		"53fa110a-", "53FA110A-",
		`"visible_injury","near_traffic"`, `"near_traffic","visible_injury"`,
		`"2026-11-06T08:30:00Z"`, `"2026-11-06T08:30:00.000Z"`,
		`"lat":0,"lon":0,"source":"manual"`, `"lon":-0.0,"source":"manual","accuracy_m":null,"lat":-0,"confirmed":true`,
		`"urgency":"standard"`, `"urgency":"standard","description":null,"private_landmark":null`,
	).Replace(createFixture)
	got, key, ok := readFixture(body, "application/json; charset=utf-8", "demo-create-key-1")
	if !ok || key != "demo-create-key-1" || !reflect.DeepEqual(got, want) {
		t.Fatal("equivalent commands normalized differently")
	}
	if math.Signbit(got.Location.Lat) || math.Signbit(got.Location.Lon) {
		t.Fatal("negative zero survived normalization")
	}

	body = strings.NewReplacer(
		`"source":"manual"`, `"source":"gps","confirmed":true,"accuracy_m":-0`,
		`08:30:00Z`, `08:30:00.000000001Z`,
		`"urgency":"standard"`, `"urgency":"standard","description":"DEMO \ud83d\udc15\t\r\n"`,
	).Replace(createFixture)
	got, _, ok = readFixture(body, "application/json", "demo-create-key-1")
	if !ok || got.Location.AccuracyM == nil || math.Signbit(*got.Location.AccuracyM) ||
		got.ObservedAt.Nanosecond() != 1 || got.Description == nil || *got.Description != "DEMO 🐕\t\r\n" {
		t.Fatal("valid GPS request lost accuracy, timestamp precision or Unicode text")
	}
}

func TestReadCreateRejectsMalformedOrUnsupportedFields(t *testing.T) {
	tests := []struct {
		name string
		old  string
		new  string
	}{
		{"unknown", `"animal_type":"dog"`, `"animal_type":"dog","photo_ids":[]`},
		{"wrong casing", `"animal_type"`, `"Animal_Type"`},
		{"duplicate escaped name", `"animal_type":"dog"`, `"animal_type":"dog","animal_\u0074ype":"cat"`},
		{"duplicate nullable field", `"urgency":"standard"`, `"urgency":"standard","description":null,"description":null`},
		{"invalid UUID", "53fa110a-", "53fa110g-"},
		{"null related ID", `"urgency":"standard"`, `"urgency":"standard","related_case_id":null`},
		{"null boolean", `"reporter_is_nearby":false`, `"reporter_is_nearby":null`},
		{"trailing value", "\n}", "\n} {}"},
		{"duplicate observation", `"near_traffic"`, `"visible_injury"`},
		{"null observation", `"near_traffic"`, `null`},
		{"null observation list", `["visible_injury","near_traffic"]`, `null`},
		{"unknown observation", `"near_traffic"`, `"elsewhere"`},
		{"invalid date", "2026-11-06", "2026-11-31"},
		{"non UTC", "08:30:00Z", "08:30:00+00:00"},
		{"comma seconds", "08:30:00Z", "08:30:00,1Z"},
		{"too precise", "08:30:00Z", "08:30:00.0000000001Z"},
		{"absent latitude", `"lat":0,`, ""},
		{"duplicate longitude", `"lon":0,`, `"lon":0,"lon":0,`},
		{"bad latitude", `"lat":0`, `"lat":91`},
		{"null longitude", `"lon":0`, `"lon":null`},
		{"unconfirmed GPS", `"source":"manual"`, `"source":"gps"`},
		{"explicit false confirmation", `"source":"manual"`, `"source":"manual","confirmed":false`},
		{"null confirmation", `"source":"manual"`, `"source":"manual","confirmed":null`},
		{"negative accuracy", `"source":"manual"`, `"source":"manual","accuracy_m":-1`},
		{"infinite accuracy", `"source":"manual"`, `"source":"manual","accuracy_m":1e309`},
		{"absent consent version", ",\n\t\"ugc_rules_version\":\"demo-ugc-v1\"", ""},
		{"empty consent version", "demo-ugc-v1", ""},
		{"private control", `"urgency":"standard"`, `"urgency":"standard","description":"DEMO \u0000"`},
		{"unpaired high surrogate", `"urgency":"standard"`, `"urgency":"standard","description":"DEMO \ud83d"`},
		{"unpaired low surrogate", `"urgency":"standard"`, `"urgency":"standard","description":"DEMO \udc15"`},
		{"oversized private text", `"urgency":"standard"`, `"urgency":"standard","private_landmark":"` + strings.Repeat("🐾", 301) + `"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.Replace(createFixture, tt.old, tt.new, 1)
			if body == createFixture {
				t.Fatal("test setup did not change the fixture")
			}
			if _, _, ok := readFixture(body, "application/json", "demo-create-key-1"); ok {
				t.Fatal("invalid cmd accepted")
			}
		})
	}
}

func TestReadCreateRequiresOneValidKeyAndLimitedJSON(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		contentType string
		keys        []string
	}{
		{"missing key", createFixture, "application/json", nil},
		{"duplicate keys", createFixture, "application/json", []string{"demo-create-key-1", "demo-create-key-1"}},
		{"combined keys", createFixture, "application/json", []string{"demo-create-key-1,demo-create-key-1"}},
		{"wrong content type", createFixture, "text/plain", []string{"demo-create-key-1"}},
		{"oversized body", createFixture + strings.Repeat(" ", maxCreateBytes), "application/json", []string{"demo-create-key-1"}},
		{"invalid UTF-8", createFixture + "\xff", "application/json", []string{"demo-create-key-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, ok := readFixture(tt.body, tt.contentType, tt.keys...); ok {
				t.Fatal("invalid request accepted")
			}
		})
	}
}

func TestExactLocationProjectionOmitsConfirmation(t *testing.T) {
	location, ok := parseCreateLocation([]byte(`{"lat":0,"lon":0,"source":"gps","confirmed":true}`))
	if !ok {
		t.Fatal("valid GPS request rejected")
	}
	raw, err := json.Marshal(location)
	if err != nil || string(raw) != `{"lat":0,"lon":0,"source":"gps","accuracy_m":null}` {
		t.Fatalf("unexpected location projection: %s", raw)
	}
}

func readFixture(body, contentType string, keys ...string) (command.Create, string, bool) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/cases", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", contentType)
	for _, key := range keys {
		c.Request.Header.Add("Idempotency-Key", key)
	}
	return readCreate(c)
}
