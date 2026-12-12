package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// These requests are flat objects with string members. Read one member at a
// time so duplicate names, explicit nulls and unknown fields are rejected.
func ReadStringObject(c *gin.Context, allowed ...string) (map[string]string, bool) {
	return ReadStringObjectLimit(c, 4096, allowed...)
}

// ReadStringObjectLimit applies the same strict decoding to larger bounded commands.
func ReadStringObjectLimit(c *gin.Context, maxBytes int64, allowed ...string) (map[string]string, bool) {
	return readStringObject(c, maxBytes, false, allowed)
}

// ReadStrictStringObject also rejects unpaired UTF-16 escapes before JSON
// decoding could replace them and silently change a replay digest.
func ReadStrictStringObject(c *gin.Context, maxBytes int64, allowed ...string) (map[string]string, bool) {
	return readStringObject(c, maxBytes, true, allowed)
}

func readStringObject(c *gin.Context, maxBytes int64, strict bool, allowed []string) (map[string]string, bool) {
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" {
		return nil, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes))
	if err != nil || !utf8.Valid(body) || strict && !validUnicodeEscapes(body) {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, false
	}
	result := make(map[string]string, len(allowed))
	for decoder.More() {
		token, err := decoder.Token()
		name, isString := token.(string)
		if err != nil || !isString {
			return nil, false
		}
		_, seen := result[name]
		if seen || !slices.Contains(allowed, name) {
			return nil, false
		}
		var value *string
		if err := decoder.Decode(&value); err != nil || value == nil {
			return nil, false
		}
		result[name] = *value
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return nil, false
	}
	_, err = decoder.Token()
	return result, err == io.EOF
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
