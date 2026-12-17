package query

import (
	"bytes"
	"context"
	"encoding/json"
	cursorfmt "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/query/cursor"
	"math"
	"sort"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Filter struct {
	RegionID   value.ID
	AnimalType string
	Situation  string
	Status     string
	BBox       *[4]float64
	Center     geo.Point
	RadiusM    int32
}

type SearchPosition struct {
	ID        value.ID
	UpdatedAt time.Time
	DistanceM float64
}

const MaxAreaM2 = 10_000_000_000

type Match struct {
	model.PublicCase
	DistanceM float64
	RadiusCap int32
}

type SearchReader interface {
	Recent(context.Context, Filter, SearchPosition, int) ([]Match, error)
	Spatial(context.Context, Filter, int) ([]Match, error)
	RadiusCap(context.Context, Filter) (int32, error)
}

type Search struct {
	Reader   SearchReader
	Snapshot application.Work[SearchReader]
	Cursor   application.Cursor
}

func (s Search) List(ctx context.Context, filter Filter, limit int, token string) (model.Page[model.PublicCase], error) {
	var empty model.Page[model.PublicCase]
	if limit < 1 || limit > contract.MaxPageSize {
		return empty, contract.ErrInvalid
	}
	encoded, err := json.Marshal(filter)
	if err != nil {
		return empty, err
	}
	scope := "case-public-list-v1/" + string(encoded)
	var cursor SearchPosition
	if token != "" && (!s.Cursor.Decode(scope, token, (*cursorfmt.SearchPosition)(&cursor)) || !cursor.ID.Valid || cursor.UpdatedAt.IsZero()) {
		return empty, contract.ErrInvalid
	}
	if filter.BBox != nil && BBoxArea(*filter.BBox) > MaxAreaM2 {
		return empty, contract.ErrZoomIn
	}
	var rows []Match
	if filter.BBox != nil || filter.RadiusM != 0 {
		rows, err = s.spatial(ctx, filter, cursor)
	} else {
		rows, err = s.Reader.Recent(ctx, filter, cursor, limit+1)
	}
	if err != nil {
		return empty, err
	}
	return searchPage(rows, limit, func(last Match) string {
		return s.Cursor.Encode(scope, cursorfmt.SearchPosition{ID: last.ID, UpdatedAt: last.UpdatedAt, DistanceM: last.DistanceM})
	})
}

func searchPage(rows []Match, limit int, encode func(Match) string) (model.Page[model.PublicCase], error) {
	page := model.Page[model.PublicCase]{Items: make([]model.PublicCase, 0, min(len(rows), limit))}
	if len(rows) > limit {
		next := encode(rows[limit-1])
		if next == "" {
			return page, contract.ErrUnavailable
		}
		page.NextCursor = &next
		rows = rows[:limit]
	}
	for _, row := range rows {
		page.Items = append(page.Items, row.PublicCase)
	}
	return page, nil
}

func (s Search) spatial(ctx context.Context, filter Filter, cursor SearchPosition) ([]Match, error) {
	var rows []Match
	var err error
	if filter.BBox != nil {
		rows, err = s.Reader.Spatial(ctx, filter, contract.PublicViewportMaxItems+1)
	} else {
		// Check the applicable cap and select candidates in the same snapshot.
		err = s.Snapshot(ctx, func(ctx context.Context, r SearchReader) error {
			capM, err := r.RadiusCap(ctx, filter)
			if err != nil {
				return err
			}
			if filter.RadiusM > capM {
				return contract.ErrZoomIn
			}
			rows, err = r.Spatial(ctx, filter, contract.PublicViewportMaxItems+1)
			return err
		})
	}
	if err != nil {
		return nil, err
	}
	if len(rows) > contract.PublicViewportMaxItems {
		return nil, contract.ErrZoomIn
	}
	for _, row := range rows {
		// A radius search spanning multiple regions must fit the policy of every matching region.
		if row.RadiusCap < filter.RadiusM {
			return nil, contract.ErrZoomIn
		}
	}
	if cursor.ID.Valid {
		start := sort.Search(len(rows), func(i int) bool {
			row := rows[i]
			ids := bytes.Compare(row.ID.Bytes[:], cursor.ID.Bytes[:])
			if filter.RadiusM != 0 {
				return row.DistanceM > cursor.DistanceM || (row.DistanceM == cursor.DistanceM && ids > 0)
			}
			return row.UpdatedAt.Before(cursor.UpdatedAt) || (row.UpdatedAt.Equal(cursor.UpdatedAt) && ids < 0)
		})
		rows = rows[start:]
	}
	return rows, nil
}

func BBoxArea(bounds [4]float64) float64 {
	const earthRadiusM = 6_371_008.8
	const radians = math.Pi / 180
	west, south, east, north := bounds[0]*radians, bounds[1]*radians, bounds[2]*radians, bounds[3]*radians
	// Integrate the surface between the bounding parallels on a sphere.
	return earthRadiusM * earthRadiusM * (east - west) * (math.Sin(north) - math.Sin(south))
}
