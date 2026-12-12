package query

import (
	"context"
	"errors"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type history struct {
	actor, caseID, assignment value.ID
	grant                     application.Grant
	tokens                    map[string]Position
	filter                    Filter
	rows                      []contract.Message
	reads                     int
}

func (r *history) Account(context.Context, identity.Credentials) (value.ID, error) {
	return r.actor, nil
}
func (r *history) LockRead(context.Context, value.ID) error { return nil }
func (r *history) Grant(context.Context, value.ID, value.ID) (application.Grant, error) {
	return r.grant, nil
}
func (r *history) Messages(_ context.Context, f Filter) ([]contract.Message, error) {
	r.reads++
	r.filter = f
	return r.rows, nil
}
func (r *history) Encode(scope string, p Position) (string, error) {
	token := scope + p.ID.String()
	r.tokens[token] = p
	return token, nil
}
func (r *history) Decode(scope, token string) (Position, error) {
	p, ok := r.tokens[token]
	if !ok || scope+p.ID.String() != token {
		return Position{}, contract.ErrInvalidCursor
	}
	return p, nil
}

func TestHistory(t *testing.T) {
	id := func(n byte) value.ID { return value.ID{Bytes: [16]byte{n}, Valid: true} }
	r := &history{actor: id(1), caseID: id(2), assignment: id(3), tokens: map[string]Position{}}
	r.grant = application.Grant{ResponderID: r.actor, AssignmentID: r.assignment}
	ctx := t.Context()
	h := History{Work: func(ctx context.Context, run func(context.Context, Store) error) error { return run(ctx, r) }, Cursor: r}
	read := func(token string) (contract.Page, error) {
		return h.Participant(ctx, identity.Credentials{}, r.caseID, "", token, 1)
	}
	r.rows = []contract.Message{{ID: id(4)}, {ID: id(5)}}
	page, err := read("")
	if err != nil || r.filter.Assignment != r.assignment || r.filter.Staff || r.filter.Reporter || r.filter.Limit != 2 || len(page.Items) != 1 || page.NextCursor == nil {
		t.Fatal("participant scope or lookahead lost")
	}
	r.rows = nil
	if poll, err := read(page.AfterCursor); err != nil || poll.AfterCursor != page.AfterCursor || r.filter.Start.ID != id(4) {
		t.Fatal("empty poll advanced")
	}
	r.grant.Revision++
	if _, err := read(page.AfterCursor); !errors.Is(err, contract.ErrInvalidCursor) || r.reads != 2 {
		t.Fatal("moderation cursor reused")
	}
	r.grant.AssignmentID = id(6)
	r.grant.Revision = 0
	if _, err := read(page.AfterCursor); !errors.Is(err, contract.ErrInvalidCursor) || r.reads != 2 {
		t.Fatal("cursor crossed assignments")
	}
	r.grant = application.Grant{}
	if _, err := read(""); !errors.Is(err, application.ErrMissing) || r.reads != 2 {
		t.Fatal("former responder read messages")
	}
	r.grant.Reporter = true
	if _, err := read(""); err != nil || r.filter.Assignment.Valid || !r.filter.Reporter || r.filter.Staff {
		t.Fatal("reporter scope incorrect")
	}
	staff := Staff{Reader: r, Cursor: r}
	staffPage, err := staff.Read(ctx, "purpose", r.caseID, "", 10)
	if err != nil || !r.filter.Staff || !r.filter.Forward {
		t.Fatal("staff history failed")
	}
	if _, err := staff.Read(ctx, "different", r.caseID, staffPage.AfterCursor, 10); !errors.Is(err, contract.ErrInvalidCursor) || r.reads != 4 {
		t.Fatal("staff cursor crossed a purpose")
	}
}
