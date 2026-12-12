package contract

import (
	"strconv"
)

func ExpectedCaseVersion(values []string) (int64, error) {
	if len(values) == 0 {
		return 0, ErrVersionRequired
	}
	if len(values) != 1 {
		return 0, ErrInvalid
	}
	value := values[0]
	if len(value) < 3 || len(value) > 18 || value[0] != '"' || value[len(value)-1] != '"' || value[1] == '0' {
		return 0, ErrInvalid
	}
	digits := value[1 : len(value)-1]
	for _, digit := range digits {
		if digit < '0' || digit > '9' {
			return 0, ErrInvalid
		}
	}
	version, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || version > MaxVersion {
		return 0, ErrInvalid
	}
	return version, nil
}
