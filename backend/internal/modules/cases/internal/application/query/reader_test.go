package query

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	actorID = value.ID{Bytes: [16]byte{1}, Valid: true}
	caseID  = value.ID{Bytes: [16]byte{2}, Valid: true}
	newerID = value.ID{Bytes: [16]byte{3}, Valid: true}
	grantID = value.ID{Bytes: [16]byte{4}, Valid: true}
	now     = time.Unix(1770000000, 0).UTC()
	creds   = identity.Bearer([]string{"Bearer " + strings.Repeat("a", 43)})
)

type cursor struct {
	scope string
	data  []byte
}

func (c *cursor) Encode(scope string, item any) string {
	c.scope = scope
	data, err := json.Marshal(item)
	if err != nil {
		return ""
	}
	c.data = data
	return "next"
}

func (c *cursor) Decode(scope, token string, out any) bool {
	return scope == c.scope && token == "next" && json.Unmarshal(c.data, out) == nil
}

type views struct {
	grant    model.Grant
	denied   bool
	eligible bool
	assigned bool
	after    model.Position
	events   []Event
	matches  []Match
	distance Distance
}

func (r *views) cases() Cases {
	return Cases{Cursor: &cursor{}, Work: func(ctx context.Context, run func(context.Context, Reader) error) error { return run(ctx, r) }}
}

func (r *views) Account(_ context.Context, c identity.Credentials) (value.ID, error) {
	if c.Token() == "" {
		return value.ID{}, identity.ErrRequired
	}
	return actorID, nil
}

func (r *views) Grant(context.Context, value.ID, value.ID) (model.Grant, error) {
	if r.denied {
		return model.Grant{}, contract.ErrNotFound
	}
	return r.grant, nil
}

func (r *views) Participant(_ context.Context, id, actor, grant value.ID) (model.ParticipantCase, error) {
	if actor != actorID || grant != r.grant.AssignmentID {
		return model.ParticipantCase{}, contract.ErrNotFound
	}
	return model.ParticipantCase{ID: id}, nil
}

func (r *views) Public(_ context.Context, id value.ID) (*model.PublicCase, error) {
	return &model.PublicCase{ID: id}, nil
}

func (r *views) Participants(_ context.Context, _ value.ID, assigned bool, w Window) ([]model.ParticipantCase, error) {
	r.assigned = assigned
	r.after = w.Before
	return []model.ParticipantCase{{ID: caseID, UpdatedAt: now}}, nil
}

func (r *views) Former(context.Context, value.ID, Window) ([]model.Former, error) {
	return []model.Former{{Case: model.ClosedCase{ID: newerID}, Event: model.SafeEvent{Type: "closed"}, UpdatedAt: now}}, nil
}

func (r *views) Eligible(context.Context, value.ID, Window) ([]model.EligibleCase, error) {
	if !r.eligible {
		return nil, nil
	}
	return []model.EligibleCase{{PublicCase: model.PublicCase{ID: caseID, UpdatedAt: now}}}, nil
}

func (r *views) Events(context.Context, value.ID, bool, int64, int) ([]Event, error) {
	return r.events, nil
}

func (r *views) Duplicates(_ context.Context, _ DuplicateFilter, pos Distance, _ int) ([]Match, error) {
	r.distance = pos
	return r.matches, nil
}
