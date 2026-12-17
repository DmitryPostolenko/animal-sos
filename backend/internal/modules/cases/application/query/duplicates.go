package query

import (
	"context"
	"fmt"
	cursorfmt "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/query/cursor"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type DuplicateFilter struct {
	AnimalType string
	Center     geo.Point
}

type Distance struct {
	ID        value.ID
	DistanceM float64
}

func (f DuplicateFilter) Scope() string {
	return fmt.Sprintf("cases/possible-duplicates-v1/%s/%g,%g", f.AnimalType, f.Center.Lon, f.Center.Lat)
}

func (s Cases) Duplicates(ctx context.Context, creds identity.Credentials, filter DuplicateFilter, limit int, token string) (model.Page[model.PublicCase], error) {
	return application.Execute(ctx, s.Work, creds, false, func(ctx context.Context, r Reader, _ value.ID) (model.Page[model.PublicCase], error) {
		var page model.Page[model.PublicCase]
		scope := filter.Scope()
		var after Distance
		if filter.AnimalType == "" || limit < 1 || limit > contract.MaxPageSize || (token != "" && (!s.Cursor.Decode(scope, token, (*cursorfmt.Distance)(&after)) || !after.ID.Valid || after.DistanceM < 0)) {
			return page, contract.ErrInvalid
		}
		rows, err := r.Duplicates(ctx, filter, after, limit+1)
		if err != nil {
			return page, err
		}
		return searchPage(rows, limit, func(last Match) string {
			return s.Cursor.Encode(scope, cursorfmt.Distance{ID: last.ID, DistanceM: last.DistanceM})
		})
	})
}
