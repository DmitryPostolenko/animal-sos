package contract

import (
	"regexp"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func OptionalDevice(values []string) (value.ID, bool) {
	switch len(values) {
	case 0:
		return value.ID{}, true
	case 1:
		id := value.ParseID(values[0])
		return id, id.Valid
	default:
		return value.ID{}, false
	}
}

var codePattern = regexp.MustCompile(`^[0-9]{6}$`)

func ValidCode(code string) bool { return codePattern.MatchString(code) }
