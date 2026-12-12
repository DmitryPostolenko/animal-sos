package query

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Event struct {
	Sequence int64
	Safe     model.SafeEvent
	Private  *model.ParticipantEvent
}

type EventPage interface{ eventPage() }

func (Timeline[T]) eventPage() {}

type Timeline[T model.SafeEvent | model.ParticipantEvent] struct {
	View string `json:"view"`
	model.Page[T]
}

func (s Cases) Events(ctx context.Context, creds identity.Credentials, id value.ID, cursor string, limit int) (EventPage, error) {
	if limit < 1 || limit > contract.MaxPageSize {
		return nil, contract.ErrInvalid
	}
	return application.Execute(ctx, s.Work, creds, false, func(ctx context.Context, r Reader, actor value.ID) (EventPage, error) {
		grant, err := r.Grant(ctx, id, actor)
		if errors.Is(err, contract.ErrNotFound) {
			former, err := FormerAssignment(ctx, r, id, actor)
			if err != nil {
				return nil, err
			}
			if cursor != "" {
				return nil, contract.ErrInvalid
			}
			return Timeline[model.SafeEvent]{View: "safe", Page: model.Page[model.SafeEvent]{Items: []model.SafeEvent{former.Event}}}, nil
		}
		if err != nil {
			return nil, err
		}
		return s.timeline(ctx, r, id, actor, grant, cursor, limit)
	})
}

func (s Cases) timeline(ctx context.Context, r Reader, id, actor value.ID, g model.Grant, cursor string, limit int) (EventPage, error) {
	scope := "cases/events/" + id.String() + "/"
	participant := g.Reporter || g.AssignmentID.Valid
	switch {
	case g.Reporter:
		scope += "reported/" + actor.String()
	case g.AssignmentID.Valid:
		scope += "assigned/" + actor.String() + "/" + g.AssignmentID.String()
	default:
		scope += "safe"
	}
	var after int64
	if cursor != "" && (!s.Cursor.Decode(scope, cursor, &after) || after < 1) {
		return nil, contract.ErrInvalid
	}
	rows, err := r.Events(ctx, id, participant, after, limit+1)
	if err != nil {
		return nil, err
	}
	var next *string
	if len(rows) > limit {
		token := s.Cursor.Encode(scope, rows[limit-1].Sequence)
		if token == "" {
			return nil, contract.ErrUnavailable
		}
		next = &token
		rows = rows[:limit]
	}
	if participant {
		items := make([]model.ParticipantEvent, 0, len(rows))
		for _, row := range rows {
			if row.Private == nil {
				return nil, contract.ErrUnavailable
			}
			items = append(items, *row.Private)
		}
		return Timeline[model.ParticipantEvent]{View: "private", Page: model.Page[model.ParticipantEvent]{Items: items, NextCursor: next}}, nil
	}
	items := make([]model.SafeEvent, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.Safe)
	}
	return Timeline[model.SafeEvent]{View: "safe", Page: model.Page[model.SafeEvent]{Items: items, NextCursor: next}}, nil
}
