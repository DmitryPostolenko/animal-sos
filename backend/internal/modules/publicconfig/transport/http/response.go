package transport

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/publicconfig/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type flags struct {
	Reports   bool `json:"reports_enabled"`
	Media     bool `json:"media_upload_enabled"`
	OneTime   bool `json:"support_one_time_enabled"`
	Monthly   bool `json:"support_monthly_enabled"`
	Geocoding bool `json:"geocoding_enabled"`
}

type limits struct {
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

type response struct {
	Flags   flags      `json:"flags"`
	Limits  limits     `json:"limits"`
	Regions []value.ID `json:"enabled_region_ids"`
	Terms   string     `json:"terms_version"`
	Privacy string     `json:"privacy_version"`
	Mode    string     `json:"service_mode"`
	Message *string    `json:"service_message_key"`
	Rules   string     `json:"ugc_rules_version"`
}

func project(s query.Settings) response {
	return response{
		Flags: flags{
			Reports: s.Flags.Reports, Media: s.Flags.Media, OneTime: s.Flags.OneTime,
			Monthly: s.Flags.Monthly, Geocoding: s.Flags.Geocoding,
		},
		Limits: limits{
			Publication: s.Limits.Publication, ListDefault: s.Limits.ListDefault,
			ListMax: s.Limits.ListMax, ViewportMax: s.Limits.ViewportMax,
			MinChars: s.Limits.MinChars, MaxChars: s.Limits.MaxChars, DebounceMS: s.Limits.DebounceMS,
			Results: s.Limits.Results, PerMinute: s.Limits.PerMinute,
		},
		Regions: s.Regions, Terms: s.Terms, Privacy: s.Privacy, Rules: s.Rules,
		Mode: s.Mode, Message: s.Message,
	}
}
