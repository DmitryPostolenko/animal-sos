package query

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/publicconfig/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Config struct {
	TermsVersion, PrivacyVersion, UGCRulesVersion string
	AllowReports, AllowMedia                      bool
}

type Flags struct {
	Reports   bool `json:"reports_enabled"`
	Media     bool `json:"media_upload_enabled"`
	OneTime   bool `json:"support_one_time_enabled"`
	Monthly   bool `json:"support_monthly_enabled"`
	Geocoding bool `json:"geocoding_enabled"`
}

type Limits struct {
	Publication int `json:"case_creation_per_hour"`
	ListDefault int `json:"list_default"`
	ListMax     int `json:"list_max"`
	ViewportMax int `json:"public_viewport_max_items"`
	MinChars    int `json:"geocode_min_query_chars"`
	MaxChars    int `json:"geocode_max_query_chars"`
	DebounceMS  int `json:"geocode_search_debounce_ms"`
	Results     int `json:"geocode_search_max_results"`
	PerMinute   int `json:"geocode_requests_per_minute"`
}

type Settings struct {
	Flags   Flags      `json:"flags"`
	Limits  Limits     `json:"limits"`
	Regions []value.ID `json:"enabled_region_ids"`
	Terms   string     `json:"terms_version"`
	Privacy string     `json:"privacy_version"`
	Mode    string     `json:"service_mode"`
	Message *string    `json:"service_message_key"`
	Rules   string     `json:"ugc_rules_version"`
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
	status := domain.Status(cfg.AllowReports, cfg.AllowMedia, len(ids) > 0)
	return Settings{
		Flags: Flags{Reports: status.Reports, Media: status.Media},
		Limits: Limits{
			Publication: cases.PublicationLimit, ListDefault: cases.DefaultPageSize, ListMax: cases.MaxPageSize,
			ViewportMax: cases.PublicViewportMaxItems, MinChars: geo.MinQueryChars, MaxChars: geo.MaxQueryChars,
			DebounceMS: 400, Results: geo.MaxSuggestions, PerMinute: 30,
		},
		Regions: ids, Terms: cfg.TermsVersion, Privacy: cfg.PrivacyVersion, Rules: cfg.UGCRulesVersion,
		Mode: status.Mode, Message: status.MessageKey,
	}, nil
}
