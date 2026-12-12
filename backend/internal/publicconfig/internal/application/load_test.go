package application

import (
	"context"
	"testing"
)

type coverage []string

func (r coverage) ListEnabledRegionIDs(context.Context) ([]string, error) { return r, nil }
func TestReportsAndMediaRequireCoverage(t *testing.T) {
	for _, tc := range []struct {
		regions                 coverage
		reports, media, enabled bool
	}{
		{nil, true, true, false}, {coverage{"pilot"}, false, true, false}, {coverage{"pilot"}, true, false, true}, {coverage{"pilot"}, true, true, true},
	} {
		ids, state, err := Load(t.Context(), tc.regions, tc.reports, tc.media)
		if err != nil || ids == nil || state.Reports != tc.enabled || state.Media != (tc.media && tc.enabled) || (state.MessageKey == nil) != tc.enabled {
			t.Error("unexpected availability")
		}
	}
}
