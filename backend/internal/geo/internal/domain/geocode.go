package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type Bounds struct {
	West, South, East, North float64
}

type Result struct {
	ProviderRef string   `json:"provider_ref"`
	Label       string   `json:"label"`
	Point       Point    `json:"point"`
	AccuracyM   *float64 `json:"accuracy_m"`
}

func ValidResult(result Result) bool {
	return CleanText(result.ProviderRef, 1, 255) && CleanText(result.Label, 1, 300) &&
		result.Point.Valid() && (result.AccuracyM == nil || (*result.AccuracyM >= 0 && *result.AccuracyM <= 40_000_000))
}

func CleanText(input string, minLength, maxLength int) bool {
	length := utf8.RuneCountInString(input)
	return utf8.ValidString(input) && length >= minLength && length <= maxLength &&
		!strings.ContainsFunc(input, unicode.IsControl)
}
