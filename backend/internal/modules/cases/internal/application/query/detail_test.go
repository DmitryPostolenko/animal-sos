package query

import (
	"errors"
	"reflect"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
)

func TestCaseAudience(t *testing.T) {
	ctx := t.Context()
	r := &views{}
	s := r.cases()
	check := func(c identity.Credentials, want model.Detail) {
		t.Helper()
		got, err := s.Detail(ctx, c, caseID)
		if err != nil || reflect.TypeOf(got) != reflect.TypeOf(want) {
			t.Fatalf("got %T, %v, expected %T", got, err, want)
		}
	}
	check(identity.Credentials{}, &model.PublicCase{})
	r.eligible = true
	check(creds, model.EligibleCase{})
	r.grant.Reporter = true
	check(creds, model.ParticipantCase{})
	r.grant = model.Grant{AssignmentID: grantID}
	check(creds, model.ParticipantCase{})
	r.denied = true
	if _, err := s.Detail(ctx, identity.Credentials{}, newerID); !errors.Is(err, contract.ErrNotFound) {
		t.Fatal(err)
	}
	got, err := s.Detail(ctx, creds, newerID)
	if err != nil || got != (model.ClosedCase{ID: newerID}) {
		t.Fatalf("closed %T, %v", got, err)
	}
}

func TestTimelineAccess(t *testing.T) {
	ctx := t.Context()
	r := &views{grant: model.Grant{AssignmentID: grantID}, events: []Event{{Sequence: 1, Private: &model.ParticipantEvent{}}, {Sequence: 2}}}
	s := r.cases()
	got, err := s.Events(ctx, creds, caseID, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	page := got.(Timeline[model.ParticipantEvent])
	if page.View != "private" || len(page.Items) != 1 || page.NextCursor == nil {
		t.Fatal("private page")
	}
	r.grant = model.Grant{}
	if _, err = s.Events(ctx, creds, caseID, *page.NextCursor, 1); !errors.Is(err, contract.ErrInvalid) {
		t.Fatal("reused private cursor", err)
	}
	got, err = s.Events(ctx, creds, caseID, "", 2)
	if err != nil || got.(Timeline[model.SafeEvent]).View != "safe" {
		t.Fatal(err)
	}
	r.grant.Reporter = true
	if _, err = s.Events(ctx, creds, caseID, "", 2); !errors.Is(err, contract.ErrUnavailable) {
		t.Fatal("incomplete private timeline", err)
	}
	r.denied = true
	got, err = s.Events(ctx, creds, newerID, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	former := got.(Timeline[model.SafeEvent])
	if len(former.Items) != 1 || former.Items[0].Type != "closed" || former.NextCursor != nil {
		t.Fatal("former assignee timeline")
	}
}

func TestScopedPages(t *testing.T) {
	ctx := t.Context()
	r := &views{eligible: true}
	s := r.cases()
	for _, scope := range []string{"reported", "active", "eligible", "accepted"} {
		if _, err := s.List(ctx, identity.Credentials{}, scope, "", 1); !errors.Is(err, identity.ErrRequired) {
			t.Fatal(scope, err)
		}
		page, err := s.List(ctx, creds, scope, "", 1)
		if err != nil || len(page.Items) != 1 || page.Scope != scope {
			t.Fatal(scope, err)
		}
		switch scope {
		case "accepted":
			if page.Items[0] != (model.ClosedCase{ID: newerID}) || page.NextCursor == nil {
				t.Fatal("merged sequence lost its ID tiebreaker")
			}
			if _, err = s.List(ctx, creds, "active", *page.NextCursor, 1); !errors.Is(err, contract.ErrInvalid) {
				t.Fatal("scope changed", err)
			}
			if _, err = s.List(ctx, creds, scope, *page.NextCursor, 1); err != nil || r.after.ID != newerID || !r.after.UpdatedAt.Equal(now) {
				t.Fatal("page position", err)
			}
		case "eligible":
			if _, ok := page.Items[0].(model.EligibleCase); !ok {
				t.Fatal("wrong audience")
			}
		default:
			if r.assigned != (scope == "active") {
				t.Fatal(scope)
			}
		}
	}
	for _, n := range []int{0, -1, contract.MaxPageSize + 1} {
		if _, err := s.List(ctx, creds, "active", "", n); !errors.Is(err, contract.ErrInvalid) {
			t.Fatal(n, err)
		}
		if _, err := s.Events(ctx, creds, caseID, "", n); !errors.Is(err, contract.ErrInvalid) {
			t.Fatal(n, err)
		}
	}
}
