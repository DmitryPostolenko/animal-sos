package value

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ID distinguishes an absent reference from a supplied all-zero UUID.
type ID struct {
	Bytes [16]byte
	Valid bool
}

func ParseID(input string) ID {
	if len(input) != 36 || input[8] != '-' || input[13] != '-' || input[18] != '-' || input[23] != '-' {
		return ID{}
	}
	var id ID
	n, err := hex.Decode(id.Bytes[:], []byte(strings.ReplaceAll(input, "-", "")))
	if err != nil || n != 16 {
		return ID{}
	}
	id.Valid = true
	return id
}

func (id ID) String() string {
	if !id.Valid {
		return ""
	}
	b := id.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (id ID) MarshalJSON() ([]byte, error) {
	if !id.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(id.String())
}

func (id *ID) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*id = ID{}
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsed := ParseID(s)
	if !parsed.Valid {
		return errors.New("invalid UUID")
	}
	*id = parsed
	return nil
}
