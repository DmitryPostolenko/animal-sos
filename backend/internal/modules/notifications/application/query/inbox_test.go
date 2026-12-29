package query

import (
	"context"
	"errors"
	"testing"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type mailbox struct {
	owner, first value.ID
	scope        string
	position     Position
	calls        int
	outreach     bool
}

func (m *mailbox) Account(context.Context, identity.Credentials) (value.ID, error) {
	return m.owner, nil
}
func (m *mailbox) List(_ context.Context, owner value.ID, pos Position, n int, outreach bool) ([]Notice, error) {
	m.calls++
	m.outreach = outreach
	if owner != m.owner || n != 2 {
		return nil, errors.New("wrong page scope")
	}
	if pos.ID.Valid {
		return nil, nil
	}
	return []Notice{{ID: m.first, CreatedAt: time.Unix(5, 0)}, {}}, nil
}
func (m *mailbox) Detail(_ context.Context, owner, id value.ID, _ bool) (*Notice, error) {
	if owner != m.owner || id != m.first {
		return nil, nil
	}
	return &Notice{ID: id, EligibilityCaseStatus: "open"}, nil
}
func (m *mailbox) Encode(scope string, v Position) string {
	m.scope = scope
	m.position = v
	return "next"
}
func (m *mailbox) Decode(scope, token string, v *Position) bool {
	*v = m.position
	return token == "next" && scope == m.scope
}
func TestInbox(t *testing.T) {
	m := &mailbox{owner: value.ID{Valid: true}, first: value.ID{Valid: true, Bytes: [16]byte{1}}}
	ctx, c := t.Context(), identity.Credentials{}
	s := Inbox{Work: func(ctx context.Context, fn func(context.Context, Reader) error) error { return fn(ctx, m) }, Cursor: m}
	page, err := s.List(ctx, c, "", 1, false)
	if err != nil || len(page.Items) != 1 || page.NextCursor == nil || m.position.ID != m.first {
		t.Fatal("invalid lookahead")
	}
	next, err := s.List(ctx, c, *page.NextCursor, 1, false)
	if err != nil || next.Items == nil || len(next.Items) != 0 || next.NextCursor != nil {
		t.Fatal("empty page not stable")
	}
	if _, err := s.List(ctx, c, *page.NextCursor, 1, true); !errors.Is(err, application.ErrInvalid) || m.calls != 2 || m.outreach {
		t.Fatal("legacy cursor was reused for outreach")
	}
	m.owner.Bytes[0] = 7
	if _, err := s.List(ctx, c, *page.NextCursor, 1, false); !errors.Is(err, application.ErrInvalid) || m.calls != 2 {
		t.Fatal("cursor crossed accounts")
	}
	page, err = s.List(ctx, c, "", 1, true)
	if err != nil || !m.outreach || page.NextCursor == nil {
		t.Fatal("outreach option lost before pagination")
	}
	if _, err := s.List(ctx, c, *page.NextCursor, 1, false); !errors.Is(err, application.ErrInvalid) || m.calls != 3 {
		t.Fatal("outreach cursor was reused for the legacy list")
	}
	if got, err := s.Detail(ctx, c, m.first, false); err != nil || got.EligibilityCaseStatus != "" {
		t.Fatal("unsolicited case state")
	}
	if got, err := s.Detail(ctx, c, m.first, true); err != nil || got.EligibilityCaseStatus != "open" {
		t.Fatal("eligible state not delivered")
	}
	if _, err := s.Detail(ctx, c, m.owner, true); !errors.Is(err, application.ErrMissing) {
		t.Fatal("unknown notification disclosed")
	}
}
