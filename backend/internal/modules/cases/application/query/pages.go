package query

import (
	"bytes"
	"context"
	cursorfmt "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/query/cursor"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ScopedPage struct {
	Scope string
	model.Page[model.Detail]
}

type entry struct {
	pos    model.Position
	detail model.Detail
}

// List returns the requesting account's reported, eligible, active or accepted cases.
func (s Cases) List(ctx context.Context, creds identity.Credentials, scope, token string, limit int) (ScopedPage, error) {
	if limit < 1 || limit > contract.MaxPageSize {
		return ScopedPage{}, contract.ErrInvalid
	}
	return application.Execute(ctx, s.Work, creds, true, func(ctx context.Context, r Reader, actor value.ID) (ScopedPage, error) {
		page := ScopedPage{Scope: scope, Page: model.Page[model.Detail]{Items: []model.Detail{}}}
		cursorScope := "cases/" + scope + "/" + actor.String()
		if scope == "eligible" {
			cursorScope = "cases/responder/eligible/" + actor.String()
		}
		w := Window{Limit: limit + 1}
		if token != "" && (!s.Cursor.Decode(cursorScope, token, (*cursorfmt.Position)(&w.Before)) || !w.Before.ID.Valid || w.Before.UpdatedAt.IsZero()) {
			return page, contract.ErrInvalid
		}
		entries, err := listEntries(ctx, r, actor, scope, w)
		if err != nil {
			return page, err
		}
		if len(entries) > limit {
			next := s.Cursor.Encode(cursorScope, cursorfmt.Position(entries[limit-1].pos))
			if next == "" {
				return page, contract.ErrUnavailable
			}
			page.NextCursor = &next
			entries = entries[:limit]
		}
		for _, item := range entries {
			page.Items = append(page.Items, item.detail)
		}
		return page, nil
	})
}

func listEntries(ctx context.Context, r Reader, actor value.ID, scope string, w Window) ([]entry, error) {
	var entries []entry
	switch scope {
	case "eligible":
		rows, err := r.Eligible(ctx, actor, w)
		if err != nil {
			return nil, err
		}
		for _, item := range rows {
			entries = append(entries, entry{model.Position{ID: item.ID, UpdatedAt: item.UpdatedAt}, item})
		}
		return entries, nil
	case "reported", "active", "accepted":
	default:
		return nil, contract.ErrInvalid
	}
	active, err := r.Participants(ctx, actor, scope != "reported", w)
	if err != nil {
		return nil, err
	}
	for _, item := range active {
		entries = append(entries, entry{model.Position{ID: item.ID, UpdatedAt: item.UpdatedAt}, item})
	}
	if scope != "accepted" {
		return entries, nil
	}
	closed, err := r.Former(ctx, actor, w)
	if err != nil {
		return nil, err
	}
	for _, item := range closed {
		entries = append(entries, entry{model.Position{ID: item.Case.ID, UpdatedAt: item.UpdatedAt}, item.Case})
	}
	slices.SortFunc(entries, func(a, b entry) int {
		if byTime := b.pos.UpdatedAt.Compare(a.pos.UpdatedAt); byTime != 0 {
			return byTime
		}
		return bytes.Compare(b.pos.ID.Bytes[:], a.pos.ID.Bytes[:])
	})
	return entries, nil
}
