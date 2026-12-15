package architecture

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

type sqlWrite struct{ table, verb string }

var rescueTables = []string{"outbox_jobs", "operator_tasks", "case_response_observations"}

type sqlToken struct {
	text string
	kind byte
}

func (t sqlToken) word(s string) bool { return t.kind == 'w' && t.text == s }

func (t sqlToken) identifier() string {
	switch t.kind {
	case 'w':
		return t.text
	case '"':
		if len(t.text) >= 2 && t.text[len(t.text)-1] == '"' {
			return strings.ReplaceAll(t.text[1:len(t.text)-1], `""`, `"`)
		}
	}
	return ""
}

func rescueSQL(source string) ([]sqlWrite, string) {
	return boundedSQLWrites(source, rescueTables)
}

func boundedSQLWrites(source string, tables []string) ([]sqlWrite, string) {
	tokens := sqlTokens(source)
	if len(tokens) == 0 || tokens[0].kind != 'w' {
		return nil, ""
	}
	switch tokens[0].text {
	case "select", "with", "insert", "update", "delete", "set", "explain":
	default:
		return nil, ""
	}
	var writes []sqlWrite
	for i, token := range tokens {
		if token.kind != 'w' || i+1 == len(tokens) {
			continue
		}
		after := i + 1
		switch token.text {
		case "insert":
			if !tokens[after].word("into") {
				continue
			}
			after++
		case "delete":
			if !tokens[after].word("from") {
				continue
			}
			after++
		case "update":
		default:
			continue
		}
		table, end := boundedSQLTarget(tokens, after, tables)
		if table != "" && (token.text != "update" || updateHasSet(tokens[end:])) {
			writes = append(writes, sqlWrite{table, strings.ToUpper(token.text)})
		}
	}
	if len(writes) == 0 {
		return nil, ""
	}
	// Token separators preserve meaningful token boundaries; quoted content
	// and the whole statement (including other CTE legs) are fingerprinted.
	normalized := make([]string, len(tokens))
	for i, tok := range tokens {
		normalized[i] = tok.text
	}
	return writes, fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(normalized, "\x00"))))
}

func boundedSQLTarget(tokens []sqlToken, i int, tables []string) (string, int) {
	if i < len(tokens) && tokens[i].word("only") {
		i++
	}
	if i >= len(tokens) {
		return "", 0
	}
	table := tokens[i].identifier()
	i++
	if i < len(tokens) && tokens[i].text == "." {
		if table != "public" || i+1 >= len(tokens) {
			return "", 0
		}
		table = tokens[i+1].identifier()
		i += 2
	}
	for _, watched := range tables {
		if table == watched {
			return table, i
		}
	}
	return "", 0
}

func updateHasSet(tokens []sqlToken) bool {
	if len(tokens) > 0 && tokens[0].text == "*" {
		tokens = tokens[1:]
	}
	if len(tokens) > 0 && tokens[0].word("as") {
		tokens = tokens[1:]
	}
	return (len(tokens) > 0 && tokens[0].word("set")) ||
		(len(tokens) > 1 && tokens[0].identifier() != "" && tokens[1].word("set"))
}

// sqlTokens is a deliberately small lexer for the guarded PostgreSQL forms,
// not a grammar. Keep quoted text opaque, skip comments (including nested
// block comments), and retain word, identifier and operator boundaries.
func sqlTokens(s string) []sqlToken {
	var out []sqlToken
	for len(s) > 0 {
		c := s[0]
		var end int
		kind := byte('x')
		switch {
		case strings.ContainsRune(" \t\r\n\v\f", rune(c)):
			s = s[1:]
			continue
		case strings.HasPrefix(s, "--"):
			end = strings.IndexByte(s, '\n')
			if end < 0 {
				return out
			}
			s = s[end+1:]
			continue
		case strings.HasPrefix(s, "/*"):
			s = s[sqlBlockCommentEnd(s):]
			continue
		case c == '"' || c == '\'':
			end, kind = sqlQuotedEnd(s, c, false), c
		case len(s) > 1 && (c == 'E' || c == 'e') && s[1] == '\'':
			end = 1 + sqlQuotedEnd(s[1:], '\'', true)
		case c == '$':
			end = sqlDollarEnd(s)
		case sqlWordStart(c) || sqlDigit(c):
			end = 1
			for end < len(s) && (sqlWordStart(s[end]) || sqlDigit(s[end]) || s[end] == '$') {
				end++
			}
			if sqlWordStart(c) {
				kind = 'w'
			}
		case sqlOperator(c):
			end = 1
			for end < len(s) && sqlOperator(s[end]) &&
				!strings.HasPrefix(s[end:], "--") && !strings.HasPrefix(s[end:], "/*") {
				end++
			}
		default:
			end = 1
		}
		value := s[:end]
		if kind == 'w' {
			value = strings.ToLower(value)
		}
		out = append(out, sqlToken{value, kind})
		s = s[end:]
	}
	return out
}

func sqlWordStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func sqlDigit(c byte) bool     { return c >= '0' && c <= '9' }
func sqlOperator(c byte) bool  { return strings.IndexByte("+-*/<>=~!@#%^&|`?:", c) >= 0 }

func sqlQuotedEnd(s string, quote byte, escapes bool) int {
	for i := 1; i < len(s); i++ {
		if escapes && s[i] == '\\' {
			i++
		} else if s[i] == quote {
			if i+1 == len(s) || s[i+1] != quote {
				return i + 1
			}
			i++
		}
	}
	return len(s)
}

func sqlDollarEnd(s string) int {
	i := 1
	if i < len(s) && sqlDigit(s[i]) {
		for i < len(s) && sqlDigit(s[i]) {
			i++
		}
		return i // parameter, not quoted text
	}
	if i < len(s) && sqlWordStart(s[i]) {
		for i < len(s) && (sqlWordStart(s[i]) || sqlDigit(s[i])) {
			i++
		}
	}
	if i == len(s) || s[i] != '$' {
		return 1
	}
	tag := s[:i+1]
	if end := strings.Index(s[i+1:], tag); end >= 0 {
		return i + 1 + end + len(tag)
	}
	return len(s)
}

func sqlBlockCommentEnd(s string) int {
	for i, depth := 2, 1; i+1 < len(s); i++ {
		switch s[i : i+2] {
		case "/*":
			depth++
			i++
		case "*/":
			depth--
			i++
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}
