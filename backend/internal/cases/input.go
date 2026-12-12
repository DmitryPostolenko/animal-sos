package cases

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxCreateBytes = 32 << 10

var (
	idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	caseUUIDPattern       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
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

func caseUUID(value string) pgtype.UUID {
	var id pgtype.UUID
	if caseUUIDPattern.MatchString(value) {
		_ = id.Scan(value)
	}
	return id
}

func validPrivateText(text *string, maxLength int) bool {
	return text == nil || (utf8.RuneCountInString(*text) <= maxLength &&
		!strings.ContainsFunc(*text, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
		}))
}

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
