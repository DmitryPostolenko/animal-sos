package transport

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

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application/command"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

var (
	keyPattern = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")

	phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
)

func readApplication(raw []byte) (command.Submission, bool) {
	var wire profileApplication
	if decodeObject(raw, &wire, "organization_name", "display_name", "organization_name",
		"verification_contact", "region_id", "area_center", "radius_m", "animal_types", "requested_capabilities", "availability") != nil ||
		!wire.RegionID.Valid ||
		wire.AreaCenter == nil || !validRadius(wire.RadiusM) ||
		!validAvailability(wire.Availability) || !normalizeValues(wire.AnimalTypes, validAnimal) ||
		!normalizeValues(wire.Capabilities, geo.ValidCapability) {
		return command.Submission{}, false
	}
	wire.DisplayName = strings.TrimSpace(wire.DisplayName)
	wire.Contact.Value = strings.TrimSpace(wire.Contact.Value)
	if !validText(wire.DisplayName, 80) || !validContact(wire.Contact) {
		return command.Submission{}, false
	}
	if wire.OrganizationName != nil {
		trimmed := strings.TrimSpace(*wire.OrganizationName)
		if !validText(trimmed, 120) {
			return command.Submission{}, false
		}
		wire.OrganizationName = &trimmed
	}
	return wire.input(), true
}

func readPatch(raw []byte) (command.Patch, bool) {
	var wire profilePatch
	if decodeObject(raw, &wire, "", "area_center", "radius_m", "availability", "notification_preferences") != nil ||
		(wire.AreaCenter == nil) != (wire.RadiusM == nil) ||
		(wire.RadiusM != nil && !validRadius(*wire.RadiusM)) ||
		(wire.Availability != nil && !validAvailability(*wire.Availability)) ||
		(wire.Preferences != nil && wire.Preferences.NewCasePush == nil) {
		return command.Patch{}, false
	}
	return wire.input(), wire.AreaCenter != nil || wire.Availability != nil || wire.Preferences != nil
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
		return application.ErrInvalid
	}
	seen := make(map[string]bool, len(allowed))
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || !slices.Contains(allowed, name) || seen[name] {
			return application.ErrInvalid
		}
		var field json.RawMessage
		if decoder.Decode(&field) != nil || (name != nullable && bytes.Equal(field, []byte("null"))) {
			return application.ErrInvalid
		}
		switch name {
		case "area_center":
			var point httpapi.PointInput
			if json.Unmarshal(field, &point) != nil || !geo.Point(point).Valid() {
				return application.ErrInvalid
			}
		case "verification_contact":
			if _, err := geo.ObjectFields(field, "type", "value"); err != nil {
				return application.ErrInvalid
			}
		case "notification_preferences":
			if _, err := geo.ObjectFields(field, "new_case_push"); err != nil {
				return application.ErrInvalid
			}
		}
		seen[name] = true
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
		return application.ErrInvalid
	}
	if _, err := decoder.Token(); err != io.EOF {
		return application.ErrInvalid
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

func readPilotOnboarding(raw []byte) (command.Onboarding, bool) {
	var wire pilotOnboarding
	if decodeObject(raw, &wire, "", "usage_intent", "region_id", "area_center", "radius_m", "availability") != nil {
		return command.Onboarding(wire), false
	}
	hasArea := wire.AreaCenter != nil
	if hasArea != wire.RegionID.Valid || hasArea != (wire.RadiusM != nil) {
		return command.Onboarding(wire), false
	}
	if hasArea && (!validRadius(*wire.RadiusM) || wire.Availability == nil) {
		return command.Onboarding(wire), false
	}
	if wire.Availability != nil && !validAvailability(*wire.Availability) {
		return command.Onboarding(wire), false
	}
	switch wire.Intent {
	case "request_help":
		return command.Onboarding(wire), !hasArea && wire.Availability == nil
	case "offer_help", "both":
		return command.Onboarding(wire), true
	default:
		return command.Onboarding(wire), false
	}
}
