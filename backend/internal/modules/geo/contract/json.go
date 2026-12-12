package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

var ErrInvalidObject = errors.New("invalid JSON object")

// ObjectFields rejects duplicate names, null members and trailing data before
// decoding. It also keeps JSON member names case sensitive.
func ObjectFields(raw []byte, allowed ...string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if start, err := decoder.Token(); err != nil || start != json.Delim('{') {
		return nil, ErrInvalidObject
	}
	result := make(map[string]json.RawMessage, len(allowed))
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, ErrInvalidObject
		}
		name, ok := token.(string)
		if !ok || !hasField(allowed, name) || result[name] != nil {
			return nil, ErrInvalidObject
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil || bytes.Equal(value, []byte("null")) {
			return nil, ErrInvalidObject
		}
		result[name] = value
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
		return nil, ErrInvalidObject
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrInvalidObject
	}
	return result, nil
}

func hasField(fields []string, name string) bool {
	for _, field := range fields {
		if field == name {
			return true
		}
	}
	return false
}

func (i *Interval) UnmarshalJSON(raw []byte) error {
	fields, err := ObjectFields(raw, "day_of_week", "opens_at", "closes_at")
	if err != nil || len(fields) != 3 {
		return ErrInvalidObject
	}
	if json.Unmarshal(fields["day_of_week"], &i.DayOfWeek) != nil ||
		json.Unmarshal(fields["opens_at"], &i.OpensAt) != nil ||
		json.Unmarshal(fields["closes_at"], &i.ClosesAt) != nil {
		return ErrInvalidObject
	}
	return nil
}
