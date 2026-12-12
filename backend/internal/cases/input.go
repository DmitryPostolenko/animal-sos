package cases

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxCreateBytes = 32 << 10

var (
	caseUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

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
