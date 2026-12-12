package transport

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"unicode/utf8"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

// ReadDeletionConfirmation requires the literal boolean true and exactly the
// three defined members. Duplicate names must not override a user's decision.
func ReadDeletionConfirmation(c *gin.Context) (value.ID, string, error) {
	invalid := value.ID{}
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "application/json" || c.Request.URL.RawQuery != "" {
		return invalid, "", contract.ErrInvalid
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if err != nil || !utf8.Valid(raw) {
		return invalid, "", contract.ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return invalid, "", contract.ErrInvalid
	}
	var id value.ID
	var code string
	var confirmed bool
	for d.More() {
		name, err := d.Token()
		if err != nil {
			return invalid, "", contract.ErrInvalid
		}
		switch name {
		case "challenge_id":
			var text string
			if id.Valid || d.Decode(&text) != nil {
				return invalid, "", contract.ErrInvalid
			}
			id = value.ParseID(text)
			if !id.Valid {
				return invalid, "", contract.ErrInvalid
			}
		case "code":
			if code != "" || d.Decode(&code) != nil || !contract.ValidCode(code) {
				return invalid, "", contract.ErrInvalid
			}
		case "confirm":
			token, err := d.Token()
			if confirmed || err != nil || token != true {
				return invalid, "", contract.ErrInvalid
			}
			confirmed = true
		default:
			return invalid, "", contract.ErrInvalid
		}
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') || !id.Valid || code == "" || !confirmed {
		return invalid, "", contract.ErrInvalid
	}
	if _, err := d.Token(); err != io.EOF {
		return invalid, "", contract.ErrInvalid
	}
	return id, code, nil
}
