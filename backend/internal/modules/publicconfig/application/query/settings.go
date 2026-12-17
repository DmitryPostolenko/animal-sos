package query

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Config struct {
	TermsVersion, PrivacyVersion, UGCRulesVersion string
	AllowReports, AllowMedia, AllowGeocoding      bool
}

type Flags struct {
	Reports, Media, OneTime, Monthly, Geocoding bool
}

type Limits struct {
	Publication, ListDefault, ListMax, ViewportMax     int
	MinChars, MaxChars, DebounceMS, Results, PerMinute int
}

type Settings struct {
	Flags                 Flags
	Limits                Limits
	Regions               []value.ID
	Terms, Privacy, Rules string
	Mode                  string
	Message               *string
}

type Service struct {
	Config  Config
	Regions geo.EnabledRegions
}

func (s Service) Load(ctx context.Context) (Settings, error) {
	ids, err := s.Regions.ListEnabledRegionIDs(ctx)
	if err != nil {
		return Settings{}, err
	}
	if ids == nil {
		ids = []value.ID{}
	}
	cfg := s.Config
	settings := Settings{
		Limits: Limits{
			Publication: cases.PublicationLimit, ListDefault: cases.DefaultPageSize, ListMax: cases.MaxPageSize,
			ViewportMax: cases.PublicViewportMaxItems, MinChars: geo.MinQueryChars, MaxChars: geo.MaxQueryChars,
			DebounceMS: 400, Results: geo.MaxSuggestions, PerMinute: 30,
		},
		Regions: ids, Terms: cfg.TermsVersion, Privacy: cfg.PrivacyVersion, Rules: cfg.UGCRulesVersion,
	}
	if cfg.AllowReports && len(ids) > 0 {
		settings.Mode = "normal"
		settings.Flags = Flags{Reports: true, Media: cfg.AllowMedia, Geocoding: cfg.AllowGeocoding}
	} else {
		key := "service.read_only"
		settings.Mode = "read_only"
		settings.Message = &key
	}
	return settings, nil
}
