package query

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var ErrInvalid = errors.New("invalid directory filter")

type Cursor interface {
	Encode(string, value.ID) *string
	Decode(string, string) (value.ID, bool)
}

type RegionReader interface {
	Regions(context.Context, value.ID, int) ([]Region, error)
}

type ContactReader interface {
	Exists(context.Context, value.ID) (bool, error)
	Contacts(context.Context, value.ID, value.ID, string, string, int) ([]Contact, error)
}

type Directory struct {
	RegionReader  RegionReader
	ContactReader ContactReader
	Cursor        Cursor
}

func (s Directory) Regions(ctx context.Context, limit int, token string) (Page[Region], error) {
	const scope = "regions/by-id"
	after, ok := s.Cursor.Decode(scope, token)
	if !ok || limit < 1 || limit > 100 {
		return Page[Region]{}, ErrInvalid
	}
	rows, err := s.RegionReader.Regions(ctx, after, limit+1)
	if err != nil {
		return Page[Region]{}, err
	}
	return page(rows, limit, func(row Region) *string { return s.Cursor.Encode(scope, row.ID) }), nil
}

func (s Directory) Contacts(ctx context.Context, region value.ID, category, capability string, limit int, token string) (Page[Contact], error) {
	var empty Page[Contact]
	if !region.Valid || limit < 1 || limit > 100 || category != "" && !contract.ValidContactCategory(category) || capability != "" && !contract.ValidCapability(capability) {
		return empty, ErrInvalid
	}
	scope := "contacts/by-id/" + region.String() + "/" + category + "/" + capability
	after, ok := s.Cursor.Decode(scope, token)
	if !ok {
		return empty, ErrInvalid
	}
	exists, err := s.ContactReader.Exists(ctx, region)
	if err != nil {
		return empty, err
	}
	if !exists {
		return empty, contract.ErrOutsideCoverage
	}
	rows, err := s.ContactReader.Contacts(ctx, region, after, category, capability, limit+1)
	if err != nil {
		return empty, err
	}
	return page(rows, limit, func(row Contact) *string { return s.Cursor.Encode(scope, row.ID) }), nil
}

func page[T any](rows []T, limit int, next func(T) *string) Page[T] {
	if rows == nil {
		rows = []T{}
	}
	result := Page[T]{Items: rows[:min(len(rows), limit)]}
	if len(rows) > limit {
		result.NextCursor = next(rows[limit-1])
	}
	return result
}
