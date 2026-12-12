package application

// Window describes a single ordered fetch, including one lookahead row.
type Window struct {
	Count            int
	Latest           int
	More, KeepCursor bool
}

func ReadWindow(count, limit int, forward, hasCursor bool) Window {
	w := Window{Count: min(count, limit), More: count > limit}
	if forward {
		if w.Count == 0 {
			w.KeepCursor = hasCursor
		} else {
			w.Latest = w.Count - 1
		}
	}
	return w
}
