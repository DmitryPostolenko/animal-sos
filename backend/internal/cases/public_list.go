package cases

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	publicViewportMaxAreaM2 = 10_000_000_000
	PublicViewportMaxItems  = 500
	publicSearchMaxRadiusM  = 50_000
)

var (
	zoomInRequired   = &caseProblem{status: http.StatusConflict, code: "ZOOM_IN_REQUIRED"}
	coordinateNumber = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?$`)
)

// publicCase is the closed public wire projection. Keep it independent of the participant DTO.
type publicCase struct {
	ID               pgtype.UUID `json:"id"`
	AnimalType       string      `json:"animal_type"`
	Situation        string      `json:"situation"`
	Status           string      `json:"status"`
	ObservedAt       time.Time   `json:"observed_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
	ApproximatePoint *geo.Point  `json:"approximate_point"`
	District         *string     `json:"district"`
}

func newPublicCase(id pgtype.UUID, animalType, situation, status string, observedAt, updatedAt pgtype.Timestamptz, hasPosition bool, lon, lat float64, district pgtype.Text) publicCase {
	item := publicCase{
		ID: id, AnimalType: animalType, Situation: situation, Status: status,
		ObservedAt: observedAt.Time.UTC(), UpdatedAt: updatedAt.Time.UTC(), District: textPointer(district),
	}
	if hasPosition {
		item.ApproximatePoint = &geo.Point{Lat: lat, Lon: lon}
	}
	return item
}

type publicCaseFilter struct {
	RegionID   pgtype.UUID
	AnimalType string
	Situation  string
	Status     string
	BBox       *[4]float64
	Center     geo.Point
	RadiusM    int32
}

type publicCaseCursor struct {
	ID        pgtype.UUID        `json:"id"`
	UpdatedAt pgtype.Timestamptz `json:"updated_at"`
	DistanceM float64            `json:"distance_m,omitempty"`
}

func (s *service) listPublic(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	filter, limit, rawCursor, valid := parsePublicCaseQuery(c.Request.URL.RawQuery)
	if !valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	// The filter shape determines the ordering. Bind it without binding the page size.
	encodedFilter, err := json.Marshal(filter)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	scope := "case-public-list-v1/" + string(encodedFilter)
	var cursor publicCaseCursor
	if rawCursor != "" && (!s.decodeCursor(scope, rawCursor, &cursor) || !cursor.ID.Valid || !cursor.UpdatedAt.Valid) {
		writeCaseProblem(c, invalidInput)
		return
	}
	if filter.BBox != nil && publicBBoxArea(*filter.BBox) > publicViewportMaxAreaM2 {
		writeCaseProblem(c, zoomInRequired)
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	var page casePage[publicCase]
	if filter.BBox != nil || filter.RadiusM != 0 {
		page, err = s.spatialPublicPage(ctx, filter, cursor, scope, limit)
	} else {
		page, err = s.recentPublicPage(ctx, filter, cursor, scope, limit)
	}
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

func parsePublicCaseQuery(rawQuery string) (publicCaseFilter, int, string, bool) {
	var filter publicCaseFilter
	query, limit, valid := readPageQuery(rawQuery, "bbox", "near", "radius_m", "region_id", "status", "animal_type", "situation")
	if !valid {
		return filter, 0, "", false
	}
	filter.AnimalType, filter.Situation, filter.Status = query.Get("animal_type"), query.Get("situation"), query.Get("status")
	if (filter.AnimalType != "" && !validAnimalType(filter.AnimalType)) ||
		(filter.Situation != "" && !validSituation(filter.Situation)) ||
		(filter.Status != "" && !slices.Contains([]string{"open", "accepted", "in_progress"}, filter.Status)) {
		return filter, 0, "", false
	}
	if raw := query.Get("region_id"); raw != "" {
		filter.RegionID = caseUUID(raw)
		if !filter.RegionID.Valid {
			return filter, 0, "", false
		}
	}
	bbox, near, radius := query.Get("bbox"), query.Get("near"), query.Get("radius_m")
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
	return filter, limit, query.Get("cursor"), true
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

func publicBBoxArea(bounds [4]float64) float64 {
	const earthRadiusM = 6_371_008.8
	const radians = math.Pi / 180
	west, south, east, north := bounds[0]*radians, bounds[1]*radians, bounds[2]*radians, bounds[3]*radians
	// Integrate the surface between the bounding parallels on a sphere.
	return earthRadiusM * earthRadiusM * (east - west) * (math.Sin(north) - math.Sin(south))
}

func (s *service) recentPublicPage(ctx context.Context, filter publicCaseFilter, cursor publicCaseCursor, scope string, limit int) (casePage[publicCase], error) {
	rows, err := sqlc.New(s.db).ListRecentPublicCases(ctx, sqlc.ListRecentPublicCasesParams{
		RegionID: filter.RegionID, AnimalType: filter.AnimalType, Situation: filter.Situation, Status: filter.Status,
		AfterID: cursor.ID, AfterUpdatedAt: cursor.UpdatedAt, PageSize: int32(limit + 1),
	})
	if err != nil {
		return casePage[publicCase]{}, err
	}
	page := casePage[publicCase]{Items: make([]publicCase, 0, min(limit, len(rows)))}
	for _, row := range rows[:min(limit, len(rows))] {
		page.Items = append(page.Items, newPublicCase(row.ID, row.AnimalType, row.Situation, row.Status,
			row.ObservedAt, row.UpdatedAt, row.HasPublicPosition, row.Lon, row.Lat, row.PublicArea))
	}
	if len(rows) > limit {
		last := rows[limit-1]
		next := s.encodeCursor(scope, publicCaseCursor{ID: last.ID, UpdatedAt: last.UpdatedAt})
		if next == "" {
			return casePage[publicCase]{}, unavailable
		}
		page.NextCursor = &next
	}
	return page, nil
}

func (s *service) spatialPublicPage(ctx context.Context, filter publicCaseFilter, cursor publicCaseCursor, scope string, limit int) (casePage[publicCase], error) {
	rows, err := s.spatialPublicMatches(ctx, filter)
	if err != nil {
		return casePage[publicCase]{}, err
	}
	if len(rows) > PublicViewportMaxItems {
		return casePage[publicCase]{}, zoomInRequired
	}
	for _, row := range rows {
		// A radius search spanning multiple regions must fit the policy of every matching region.
		if row.RadiusCap < filter.RadiusM {
			return casePage[publicCase]{}, zoomInRequired
		}
	}
	if cursor.ID.Valid {
		start := sort.Search(len(rows), func(i int) bool {
			row := rows[i]
			ids := bytes.Compare(row.ID.Bytes[:], cursor.ID.Bytes[:])
			if filter.RadiusM != 0 {
				return row.DistanceM > cursor.DistanceM || (row.DistanceM == cursor.DistanceM && ids > 0)
			}
			return row.UpdatedAt.Time.Before(cursor.UpdatedAt.Time) || (row.UpdatedAt.Time.Equal(cursor.UpdatedAt.Time) && ids < 0)
		})
		rows = rows[start:]
	}
	page := casePage[publicCase]{Items: make([]publicCase, 0, min(limit, len(rows)))}
	for _, row := range rows[:min(limit, len(rows))] {
		page.Items = append(page.Items, newPublicCase(row.ID, row.AnimalType, row.Situation, row.Status,
			row.ObservedAt, row.UpdatedAt, true, row.Lon, row.Lat, row.PublicArea))
	}
	if len(rows) > limit {
		last := rows[limit-1]
		next := s.encodeCursor(scope, publicCaseCursor{ID: last.ID, UpdatedAt: last.UpdatedAt, DistanceM: last.DistanceM})
		if next == "" {
			return casePage[publicCase]{}, unavailable
		}
		page.NextCursor = &next
	}
	return page, nil
}

func (s *service) spatialPublicMatches(ctx context.Context, filter publicCaseFilter) ([]sqlc.ListSpatialPublicCasesRow, error) {
	params := sqlc.ListSpatialPublicCasesParams{
		RegionID: filter.RegionID, AnimalType: filter.AnimalType, Situation: filter.Situation, Status: filter.Status,
		CenterLon: filter.Center.Lon, CenterLat: filter.Center.Lat, RadiusM: filter.RadiusM, CandidateLimit: PublicViewportMaxItems + 1,
		East: 1, North: 1, // Valid placeholder envelope for a radius search.
	}
	if filter.BBox != nil {
		params.West, params.South, params.East, params.North = filter.BBox[0], filter.BBox[1], filter.BBox[2], filter.BBox[3]
		return sqlc.New(s.db).ListSpatialPublicCases(ctx, params)
	}

	// Read the requested region policy and safe candidates in the same snapshot.
	var rows []sqlc.ListSpatialPublicCasesRow
	err := pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		queries := sqlc.New(tx)
		capM, err := queries.PublicSearchRadiusCap(ctx, sqlc.PublicSearchRadiusCapParams{
			RegionID: filter.RegionID, CenterLon: filter.Center.Lon, CenterLat: filter.Center.Lat,
		})
		if err != nil {
			return err
		}
		if filter.RadiusM > capM {
			return zoomInRequired
		}
		rows, err = queries.ListSpatialPublicCases(ctx, params)
		return err
	})
	return rows, err
}
