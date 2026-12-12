package transport

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

const maxCreateBytes = 32 << 10

var (
	idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

	observationTimePattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
)

func readCaseKey(c *gin.Context) (string, bool) {
	keys := c.Request.Header.Values("Idempotency-Key")
	if len(keys) != 1 || !idempotencyKeyPattern.MatchString(keys[0]) {
		return "", false
	}
	return keys[0], true
}

func readCaseCommand(c *gin.Context) (json.RawMessage, string, bool) {
	key, valid := readCaseKey(c)
	if !valid {
		return nil, "", false
	}
	raw, valid := readPrivateCaseJSON(c)
	return raw, key, valid
}

func readPrivateCaseJSON(c *gin.Context) (json.RawMessage, bool) {
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" {
		return nil, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxCreateBytes))
	if err != nil || !utf8.Valid(raw) || !validUnicodeEscapes(raw) {
		return nil, false
	}
	return raw, true
}

func readCreate(c *gin.Context) (command.Create, string, bool) {
	raw, key, ok := readCaseCommand(c)
	if !ok {
		return command.Create{}, "", false
	}
	cmd, ok := parseCreate(raw)
	return cmd, key, ok
}

func parseCreate(raw []byte) (command.Create, bool) {
	var cmd command.Create
	var draftID, observedAt string
	var relatedID *string
	var location json.RawMessage
	if !decodeCreateObject(raw, map[string]createField{
		"client_request_id":  {target: &draftID},
		"animal_type":        {target: &cmd.AnimalType},
		"situation":          {target: &cmd.Situation},
		"observations":       {target: &cmd.Observations},
		"urgency":            {target: &cmd.Urgency},
		"observed_at":        {target: &observedAt},
		"location":           {target: &location},
		"private_landmark":   {target: &cmd.PrivateLandmark, optional: true, nullable: true},
		"description":        {target: &cmd.Description, optional: true, nullable: true},
		"reporter_is_nearby": {target: &cmd.ReporterIsNearby},
		"related_case_id":    {target: &relatedID, optional: true},
		"ugc_rules_version":  {target: &cmd.UGCRulesVersion},
	}) {
		return command.Create{}, false
	}

	cmd.ClientRequestID = value.ParseID(draftID)
	if relatedID != nil {
		cmd.RelatedCaseID = value.ParseID(*relatedID)
		if !cmd.RelatedCaseID.Valid {
			return command.Create{}, false
		}
	}
	if !cmd.ClientRequestID.Valid || !validAnimalType(cmd.AnimalType) ||
		!validSituation(cmd.Situation) || !validUrgency(cmd.Urgency) ||
		!normalizeObservations(cmd.Observations) ||
		!validPrivateText(cmd.PrivateLandmark, 300) || !validPrivateText(cmd.Description, 2000) ||
		cmd.UGCRulesVersion == "" || utf8.RuneCountInString(cmd.UGCRulesVersion) > 80 {
		return command.Create{}, false
	}

	var ok bool
	cmd.ObservedAt, ok = parseObservationTime(observedAt)
	if !ok {
		return command.Create{}, false
	}
	cmd.Location, ok = parseCreateLocation(location)
	if !ok {
		return command.Create{}, false
	}
	return cmd, true
}

func validAnimalType(value string) bool {
	return slices.Contains([]string{"dog", "cat", "bird", "wild_mammal", "reptile", "other", "unknown"}, value)
}

func validSituation(value string) bool {
	return slices.Contains([]string{"injured", "road_accident", "ill", "trapped", "in_immediate_danger", "suspected_cruelty", "deceased", "other", "unknown"}, value)
}

func validUrgency(value string) bool {
	return slices.Contains([]string{"unknown", "standard", "urgent"}, value)
}

func parseObservationTime(value string) (time.Time, bool) {
	if !observationTimePattern.MatchString(value) {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	return parsed.UTC(), err == nil && parsed.Year() >= 1
}

func normalizeObservations(observations []string) bool {
	if len(observations) > 6 {
		return false
	}
	slices.Sort(observations)
	for i, observation := range observations {
		if !slices.Contains([]string{"not_moving", "cannot_stand", "near_traffic", "trapped", "visible_injury", "unknown"}, observation) ||
			(i > 0 && observation == observations[i-1]) {
			return false
		}
	}
	return true
}

func validPrivateText(text *string, maxLength int) bool {
	return text == nil || (utf8.RuneCountInString(*text) <= maxLength &&
		!strings.ContainsFunc(*text, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
		}))
}

func parseCreateLocation(raw []byte) (command.Location, bool) {
	var location command.Location
	var confirmed *bool
	if !decodeCreateObject(raw, map[string]createField{
		"lat":        {target: &location.Lat},
		"lon":        {target: &location.Lon},
		"source":     {target: &location.Source},
		"accuracy_m": {target: &location.AccuracyM, optional: true, nullable: true},
		"confirmed":  {target: &confirmed, optional: true},
	}) || !location.Point.Valid() ||
		!slices.Contains([]string{"gps", "manual", "address"}, location.Source) ||
		(confirmed != nil && !*confirmed) || (location.Source == "gps" && confirmed == nil) {
		return command.Location{}, false
	}

	if location.AccuracyM != nil {
		if math.IsNaN(*location.AccuracyM) || math.IsInf(*location.AccuracyM, 0) || *location.AccuracyM < 0 {
			return command.Location{}, false
		}
		*location.AccuracyM = canonicalZero(*location.AccuracyM)
	}
	location.Lat = canonicalZero(location.Lat)
	location.Lon = canonicalZero(location.Lon)
	return location, true
}

// JSON has more than one spelling of zero. Use one value in the cmd digest.
func canonicalZero(value float64) float64 {
	if value == 0 {
		return 0
	}
	return value
}

// encoding/json replaces unpaired UTF-16 surrogates. Require complete pairs
// so malformed text cannot normalize to the same cmd as a replacement rune.
func validUnicodeEscapes(raw []byte) bool {
	expectLowSurrogate := false
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			if expectLowSurrogate {
				return false
			}
			continue
		}
		i++
		if i == len(raw) {
			return false
		}
		if raw[i] != 'u' {
			if expectLowSurrogate {
				return false
			}
			continue
		}
		if len(raw)-i < 5 {
			return false
		}
		code, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		i += 4
		if err != nil || (code >= 0xdc00 && code <= 0xdfff) != expectLowSurrogate {
			return false
		}
		expectLowSurrogate = code >= 0xd800 && code <= 0xdbff
	}
	return !expectLowSurrogate
}

type createField struct {
	target   any
	optional bool
	nullable bool
}

// Decode exact JSON members and consume each matching entry to reject duplicates.
func decodeCreateObject(raw []byte, fields map[string]createField) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if start, err := decoder.Token(); err != nil || start != json.Delim('{') {
		return false
	}
	for decoder.More() {
		token, err := decoder.Token()
		name, isString := token.(string)
		field, allowed := fields[name]
		if err != nil || !isString || !allowed {
			return false
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil ||
			(!field.nullable && bytes.Equal(value, []byte("null"))) ||
			json.Unmarshal(value, field.target) != nil {
			return false
		}
		delete(fields, name)
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
		return false
	}
	for _, field := range fields {
		if !field.optional {
			return false
		}
	}
	_, err := decoder.Token()
	return err == io.EOF
}
