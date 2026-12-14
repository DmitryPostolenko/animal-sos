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
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application/command"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

type profileApplication = command.Submission
type profilePatch = command.Patch
type pilotOnboarding = command.Onboarding

var (
	keyPattern = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")

	phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
)

func readApplication(raw []byte) (profileApplication, bool) {
	var command profileApplication
	if decodeObject(raw, &command, "organization_name", "display_name", "organization_name",
		"verification_contact", "region_id", "area_center", "radius_m", "animal_types", "requested_capabilities", "availability") != nil ||
		!command.RegionID.Valid ||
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

func validContact(c application.Contact) bool {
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

func readPilotOnboarding(raw []byte) (pilotOnboarding, bool) {
	var command pilotOnboarding
	if decodeObject(raw, &command, "", "usage_intent", "region_id", "area_center", "radius_m", "availability") != nil {
		return command, false
	}
	hasArea := command.AreaCenter != nil
	if hasArea != command.RegionID.Valid || hasArea != (command.RadiusM != nil) {
		return command, false
	}
	if hasArea && (!validRadius(*command.RadiusM) || command.Availability == nil) {
		return command, false
	}
	if command.Availability != nil && !validAvailability(*command.Availability) {
		return command, false
	}
	switch command.Intent {
	case "request_help":
		return command, !hasArea && command.Availability == nil
	case "offer_help", "both":
		return command, true
	default:
		return command, false
	}
}
