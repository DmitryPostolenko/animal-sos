package application

import (
	"testing"
)

func TestOperationQueryFilters(t *testing.T) {
	const region = "55555555-1111-4111-8111-555555555555"
	for _, tt := range []struct {
		target string
		query  string
		kind   string
		state  string
	}{
		{"operator_task", "kind=no_response&state=open", "no_response", "open"},
		{"job", "kind=notification_delivery&state=retrying", "notification_delivery", "retrying"},
		{"operations", "region_id=" + region, "", ""},
	} {
		f, _, _, err := ParseDirectoryQuery(tt.query, tt.target)
		if err != nil || f.Kind != tt.kind || f.State != tt.state {
			t.Errorf("%s %q: got kind %q, state %q, err %v", tt.target, tt.query, f.Kind, f.State, err)
		}
	}
	for _, tt := range []struct{ target, query string }{
		{"operator_task", "kind=dispatch"},
		{"operator_task", "state=failed"},
		{"job", "kind=no_candidates"},
		{"job", "state=resolved"},
		{"job", "region_id=" + region + "&region_id=" + region},
		{"job", "state=ready&state=running"},
		{"operations", "limit=1"},
		{"operations", "kind=dispatch"},
		{"case", "kind=no_response"},
		{"events", "state=ready"},
	} {
		if _, _, _, err := ParseDirectoryQuery(tt.query, tt.target); err != ErrInvalidInput {
			t.Errorf("%s accepted invalid query %q", tt.target, tt.query)
		}
	}
}
