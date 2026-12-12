package cases

import (
	"context"
	"fmt"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

type duplicateSearchFilter struct {
	animalType string
	center     geo.Point
}

type duplicateSearchCursor struct {
	ID        pgtype.UUID `json:"id"`
	DistanceM float64     `json:"distance_m"`
}

func (f duplicateSearchFilter) cursorScope() string {
	return fmt.Sprintf("cases/possible-duplicates-v1/%s/%g,%g", f.animalType, f.center.Lon, f.center.Lat)
}

func parseDuplicateSearch(raw string) (duplicateSearchFilter, int, string, bool) {
	query, limit, valid := readPageQuery(raw, "animal_type", "near")
	animalType := query.Get("animal_type")
	var coordinates [2]float64
	if !valid || !validAnimalType(animalType) || !parsePublicCoordinates(query.Get("near"), coordinates[:]) {
		return duplicateSearchFilter{}, 0, "", false
	}
	filter := duplicateSearchFilter{animalType: animalType, center: geo.Point{Lon: coordinates[0], Lat: coordinates[1]}}
	return filter, limit, query.Get("cursor"), true
}

func (s *Handler) listPossibleDuplicates(c *gin.Context) {
	s.readRequest(c, false, func(ctx context.Context, q *sqlc.Queries, _ pgtype.UUID) (any, error) {
		filter, limit, rawCursor, valid := parseDuplicateSearch(c.Request.URL.RawQuery)
		if !valid {
			return nil, invalidInput
		}
		scope := filter.cursorScope()
		var after duplicateSearchCursor
		if rawCursor != "" && (!s.decodeCursor(scope, rawCursor, &after) || !after.ID.Valid || after.DistanceM < 0) {
			return nil, invalidInput
		}
		rows, err := q.ListPossibleDuplicateCases(ctx, sqlc.ListPossibleDuplicateCasesParams{
			AnimalType: filter.animalType, CenterLon: filter.center.Lon, CenterLat: filter.center.Lat,
			AfterID: after.ID, AfterDistanceM: after.DistanceM, PageSize: int32(limit + 1),
		})
		if err != nil {
			return nil, err
		}
		page := casePage[query.PublicCase]{Items: make([]query.PublicCase, 0, min(limit, len(rows)))}
		if len(rows) > limit {
			last := rows[limit-1]
			token := s.encodeCursor(scope, duplicateSearchCursor{ID: last.ID, DistanceM: last.DistanceM})
			if token == "" {
				return nil, unavailable
			}
			page.NextCursor = &token
			rows = rows[:limit]
		}
		for _, row := range rows {
			page.Items = append(page.Items, query.NewPublicCase(row.ID, row.AnimalType, row.Situation, row.Status,
				row.ObservedAt, row.UpdatedAt, true, row.Lon, row.Lat, row.PublicArea))
		}
		return page, nil
	})
}
