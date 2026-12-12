package cases

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	DefaultPageSize = 30
	MaxPageSize     = 100
	maxCursorLength = 1024
)

type casePage[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

type casePagePosition struct {
	ID        pgtype.UUID        `json:"id"`
	UpdatedAt pgtype.Timestamptz `json:"updated_at"`
}

func newCaseCursor(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// The scope binds the route, current grant or normalized search filters. It
// is authenticated alongside the position and never included in the token.
func (s *Handler) encodeCursor(scope string, value any) string {
	payload, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(s.cursor.Seal(nil, nil, payload, []byte(scope)))
}

func (s *Handler) decodeCursor(scope, raw string, out any) bool {
	if len(raw) == 0 || len(raw) > maxCursorLength {
		return false
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(data) != raw {
		return false
	}
	payload, err := s.cursor.Open(nil, nil, data, []byte(scope))
	return err == nil && json.Unmarshal(payload, out) == nil
}

func readPageQuery(raw string, extra ...string) (url.Values, int, bool) {
	params, err := url.ParseQuery(raw)
	if err != nil {
		return nil, 0, false
	}
	for name, values := range params {
		if (name != "cursor" && name != "limit" && !slices.Contains(extra, name)) ||
			len(values) != 1 || values[0] == "" {
			return nil, 0, false
		}
	}
	limit := DefaultPageSize
	if params.Has("limit") {
		limit, err = strconv.Atoi(params.Get("limit"))
		if err != nil || limit < 1 || limit > MaxPageSize {
			return nil, 0, false
		}
	}
	if len(params.Get("cursor")) > maxCursorLength {
		return nil, 0, false
	}
	return params, limit, true
}
