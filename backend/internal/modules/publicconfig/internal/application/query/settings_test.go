package query

import (
	"context"
	"slices"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type coverage []value.ID

func (r coverage) ListEnabledRegionIDs(context.Context) ([]value.ID, error) { return r, nil }

func TestReportsAndMediaRequireCoverage(t *testing.T) {
	pilot := coverage{{Valid: true}}
	for _, tc := range []struct {
		regions                 coverage
		reports, media, enabled bool
	}{
		{nil, true, true, false},
		{coverage{}, true, true, false},
		{pilot, false, true, false},
		{pilot, true, false, true},
		{pilot, true, true, true},
	} {
		use := Service{Regions: tc.regions, Config: Config{AllowReports: tc.reports, AllowMedia: tc.media, TermsVersion: "terms", PrivacyVersion: "privacy", UGCRulesVersion: "rules"}}
		got, err := use.Load(t.Context())
		if err != nil || got.Regions == nil || !slices.Equal(got.Regions, tc.regions) || got.Flags.Reports != tc.enabled || got.Flags.Media != (tc.media && tc.enabled) {
			t.Fatal("unexpected availability", err)
		}
		if tc.enabled && (got.Mode != "normal" || got.Message != nil) ||
			!tc.enabled && (got.Mode != "read_only" || got.Message == nil || *got.Message != "service.read_only") {
			t.Fatal("unexpected service mode or message")
		}
		if got.Terms != "terms" || got.Privacy != "privacy" || got.Rules != "rules" || got.Flags.Geocoding || got.Flags.Monthly || got.Flags.OneTime || got.Limits.Publication != cases.PublicationLimit {
			t.Fatal("unavailable service enabled or policy versions lost")
		}
	}
}
