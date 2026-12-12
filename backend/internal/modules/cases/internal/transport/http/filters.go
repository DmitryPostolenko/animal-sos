package transport

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const (
	publicSearchMaxRadiusM = 50_000
	maxCursorLength        = 1024
)

var coordinateNumber = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?$`)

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
	limit := contract.DefaultPageSize
	if params.Has("limit") {
		limit, err = strconv.Atoi(params.Get("limit"))
		if err != nil || limit < 1 || limit > contract.MaxPageSize {
			return nil, 0, false
		}
	}
	if len(params.Get("cursor")) > maxCursorLength {
		return nil, 0, false
	}
	return params, limit, true
}

func parsePublicCaseQuery(rawQuery string) (query.Filter, int, string, bool) {
	var filter query.Filter
	params, limit, valid := readPageQuery(rawQuery, "bbox", "near", "radius_m", "region_id", "status", "animal_type", "situation")
	if !valid {
		return filter, 0, "", false
	}
	filter.AnimalType, filter.Situation, filter.Status = params.Get("animal_type"), params.Get("situation"), params.Get("status")
	if (filter.AnimalType != "" && !validAnimalType(filter.AnimalType)) ||
		(filter.Situation != "" && !validSituation(filter.Situation)) ||
		(filter.Status != "" && !slices.Contains([]string{"open", "accepted", "in_progress"}, filter.Status)) {
		return filter, 0, "", false
	}
	if raw := params.Get("region_id"); raw != "" {
		filter.RegionID = value.ParseID(raw)
		if !filter.RegionID.Valid {
			return filter, 0, "", false
		}
	}
	bbox, near, radius := params.Get("bbox"), params.Get("near"), params.Get("radius_m")
	if (near == "") != (radius == "") || (bbox != "" && near != "") {
		return filter, 0, "", false
	}
	if bbox != "" {
		var bounds [4]float64
		if !parsePublicCoordinates(bbox, bounds[:]) || bounds[0] >= bounds[2] || bounds[1] >= bounds[3] {
			return filter, 0, "", false
		}
		filter.BBox = &bounds
	}
	if near != "" {
		var coordinates [2]float64
		meters, err := strconv.ParseInt(radius, 10, 32)
		if !parsePublicCoordinates(near, coordinates[:]) || err != nil || meters < 1 || meters > publicSearchMaxRadiusM {
			return filter, 0, "", false
		}
		filter.Center = geo.Point{Lon: coordinates[0], Lat: coordinates[1]}
		filter.RadiusM = int32(meters)
	}
	return filter, limit, params.Get("cursor"), true
}

func parsePublicCoordinates(raw string, result []float64) bool {
	parts := strings.SplitN(raw, ",", len(result)+1)
	if len(parts) != len(result) {
		return false
	}
	for i, part := range parts {
		if !coordinateNumber.MatchString(part) {
			return false
		}
		value, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return false
		}
		result[i] = canonicalZero(value)
	}
	for i := 0; i < len(result); i += 2 {
		if !(geo.Point{Lon: result[i], Lat: result[i+1]}).Valid() {
			return false
		}
	}
	return true
}

func parseDuplicateSearch(raw string) (query.DuplicateFilter, int, string, bool) {
	params, limit, valid := readPageQuery(raw, "animal_type", "near")
	animalType := params.Get("animal_type")
	var coordinates [2]float64
	if !valid || !validAnimalType(animalType) || !parsePublicCoordinates(params.Get("near"), coordinates[:]) {
		return query.DuplicateFilter{}, 0, "", false
	}
	filter := query.DuplicateFilter{AnimalType: animalType, Center: geo.Point{Lon: coordinates[0], Lat: coordinates[1]}}
	return filter, limit, params.Get("cursor"), true
}
