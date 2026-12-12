package responders

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	keyPattern   = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")
	uuidPattern  = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")
	phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
)

type contact struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

func (c *contact) UnmarshalJSON(raw []byte) error {
	type fields contact
	return decodeObject(raw, (*fields)(c), "", "type", "value")
}

type preferences struct {
	NewCasePush *bool `json:"new_case_push"`
}

func (p *preferences) UnmarshalJSON(raw []byte) error {
	type fields preferences
	return decodeObject(raw, (*fields)(p), "", "new_case_push")
}

type profileApplication struct {
	DisplayName      string      `json:"display_name"`
	OrganizationName *string     `json:"organization_name"`
	Contact          contact     `json:"verification_contact"`
	RegionID         pgtype.UUID `json:"region_id"`
	AreaCenter       *geo.Point  `json:"area_center"`
	RadiusM          int32       `json:"radius_m"`
	AnimalTypes      []string    `json:"animal_types"`
	Capabilities     []string    `json:"requested_capabilities"`
	Availability     string      `json:"availability"`
}

type profilePatch struct {
	AreaCenter   *geo.Point   `json:"area_center"`
	RadiusM      *int32       `json:"radius_m"`
	Availability *string      `json:"availability"`
	Preferences  *preferences `json:"notification_preferences"`
}

func readApplication(raw []byte) (profileApplication, bool) {
	var payload struct {
		RegionID string `json:"region_id"`
		*profileApplication
	}
	var command profileApplication
	payload.profileApplication = &command
	if decodeObject(raw, &payload, "organization_name", "display_name", "organization_name",
		"verification_contact", "region_id", "area_center", "radius_m", "animal_types", "requested_capabilities", "availability") != nil ||
		!uuidPattern.MatchString(payload.RegionID) || command.RegionID.Scan(payload.RegionID) != nil ||
		command.AreaCenter == nil || !validRadius(command.RadiusM) ||
		!validAvailability(command.Availability) || !normalizeValues(command.AnimalTypes, validAnimal) ||
		!normalizeValues(command.Capabilities, geo.ValidCapability) {
		return profileApplication{}, false
	}
	command.DisplayName = strings.TrimSpace(command.DisplayName)
	command.Contact.Value = strings.TrimSpace(command.Contact.Value)
	if !validText(command.DisplayName, 80) || !validContact(command.Contact) {
		return profileApplication{}, false
	}
	if command.OrganizationName != nil {
		trimmed := strings.TrimSpace(*command.OrganizationName)
		if !validText(trimmed, 120) {
			return profileApplication{}, false
		}
		command.OrganizationName = &trimmed
	}
	return command, true
}

func readPatch(raw []byte) (profilePatch, bool) {
	var command profilePatch
	if decodeObject(raw, &command, "", "area_center", "radius_m", "availability", "notification_preferences") != nil ||
		(command.AreaCenter == nil) != (command.RadiusM == nil) ||
		(command.RadiusM != nil && !validRadius(*command.RadiusM)) ||
		(command.Availability != nil && !validAvailability(*command.Availability)) ||
		(command.Preferences != nil && command.Preferences.NewCasePush == nil) {
		return profilePatch{}, false
	}
	return command, command.AreaCenter != nil || command.Availability != nil || command.Preferences != nil
}

func readCommand(c *gin.Context) ([]byte, string, bool) {
	keys := c.Request.Header.Values("Idempotency-Key")
	if c.Request.URL.RawQuery != "" || len(keys) != 1 || !keyPattern.MatchString(keys[0]) {
		return nil, "", false
	}
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" {
		return nil, "", false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024))
	return raw, keys[0], err == nil && utf8.Valid(raw)
}

func decodeObject(raw []byte, value any, nullable string, allowed ...string) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if start, err := decoder.Token(); err != nil || start != json.Delim('{') {
		return invalidInput
	}
	seen := make(map[string]bool, len(allowed))
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || !slices.Contains(allowed, name) || seen[name] {
			return invalidInput
		}
		var field json.RawMessage
		if decoder.Decode(&field) != nil || (name != nullable && bytes.Equal(field, []byte("null"))) {
			return invalidInput
		}
		seen[name] = true
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
		return invalidInput
	}
	if _, err := decoder.Token(); err != io.EOF {
		return invalidInput
	}
	return json.Unmarshal(raw, value)
}

func validRadius(radius int32) bool { return radius >= 1000 && radius <= 50000 }

func validAvailability(value string) bool { return value == "available" || value == "paused" }

func validAnimal(value string) bool {
	return slices.Contains([]string{"dog", "cat", "bird", "wild_mammal", "reptile", "other", "unknown"}, value)
}

func normalizeValues(values []string, valid func(string) bool) bool {
	if len(values) == 0 || len(values) > 16 {
		return false
	}
	slices.Sort(values)
	for i, value := range values {
		if !valid(value) || (i > 0 && values[i-1] == value) {
			return false
		}
	}
	return true
}

func validText(value string, max int) bool {
	return value != "" && utf8.RuneCountInString(value) <= max && !strings.ContainsFunc(value, unicode.IsControl)
}

func validContact(c contact) bool {
	if !validText(c.Value, 254) || len(c.Value) > 254 {
		return false
	}
	switch c.Type {
	case "phone":
		return phonePattern.MatchString(c.Value)
	case "email":
		address, err := mail.ParseAddress(c.Value)
		return err == nil && address.Name == "" && address.Address == c.Value
	default:
		return false
	}
}
