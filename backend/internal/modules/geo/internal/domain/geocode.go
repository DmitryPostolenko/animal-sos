package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func ValidSuggestion(ref, label string, accuracy *float64) bool {
	return CleanText(ref, 1, 255) && CleanText(label, 1, 300) &&
		(accuracy == nil || (*accuracy >= 0 && *accuracy <= 40_000_000))
}

func CleanText(input string, minLength, maxLength int) bool {
	length := utf8.RuneCountInString(input)
	return utf8.ValidString(input) && length >= minLength && length <= maxLength &&
		!strings.ContainsFunc(input, unicode.IsControl)
}
