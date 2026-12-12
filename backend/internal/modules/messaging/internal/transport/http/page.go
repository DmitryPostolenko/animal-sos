package transport

import (
	"net/url"
	"slices"
	"strconv"
)

const (
	DefaultPageSize = 30
	MaxPageSize     = 100
	maxCursorLength = 1024
)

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
