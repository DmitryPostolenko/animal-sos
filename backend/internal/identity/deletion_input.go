package identity

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

// ReadDeletionConfirmation requires the literal boolean true and exactly the
// three defined members. Duplicate names must not override a user's decision.
func ReadDeletionConfirmation(c *gin.Context) (pgtype.UUID, string, error) {
	invalid := pgtype.UUID{}
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" || c.Request.URL.RawQuery != "" {
		return invalid, "", errInvalidInput
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if err != nil || !utf8.Valid(raw) {
		return invalid, "", errInvalidInput
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return invalid, "", errInvalidInput
	}
	var id pgtype.UUID
	var code string
	var confirmed bool
	for d.More() {
		name, err := d.Token()
		if err != nil {
			return invalid, "", errInvalidInput
		}
		switch name {
		case "challenge_id":
			var value string
			if id.Valid || d.Decode(&value) != nil {
				return invalid, "", errInvalidInput
			}
			id = parseUUID(value)
			if !id.Valid {
				return invalid, "", errInvalidInput
			}
		case "code":
			if code != "" || d.Decode(&code) != nil || !codePattern.MatchString(code) {
				return invalid, "", errInvalidInput
			}
		case "confirm":
			token, err := d.Token()
			if confirmed || err != nil || token != true {
				return invalid, "", errInvalidInput
			}
			confirmed = true
		default:
			return invalid, "", errInvalidInput
		}
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') || !id.Valid || code == "" || !confirmed {
		return invalid, "", errInvalidInput
	}
	if _, err := d.Token(); err != io.EOF {
		return invalid, "", errInvalidInput
	}
	return id, code, nil
}
