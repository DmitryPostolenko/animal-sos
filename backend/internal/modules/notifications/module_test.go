package notifications_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type memoryInbox struct {
	actor value.ID
	row   query.Notice
}

func (m memoryInbox) Account(context.Context, identity.Credentials) (value.ID, error) {
	return m.actor, nil
}

func (m memoryInbox) List(_ context.Context, actor value.ID, _ query.Position, _ int, outreach bool) ([]query.Notice, error) {
	if actor != m.actor {
		return nil, identity.ErrRequired
	}
	if !outreach && (m.row.Type == "operator_reminder" || m.row.Type == "operator_contact") {
		return nil, nil
	}
	return []query.Notice{m.row}, nil
}

func (m memoryInbox) Detail(_ context.Context, actor, id value.ID, _ bool) (*query.Notice, error) {
	if actor == m.actor && id == m.row.ID {
		return &m.row, nil
	}
	return nil, nil
}

func (m memoryInbox) MarkRead(_ context.Context, actor, id value.ID) (bool, error) {
	return actor == m.actor && id == m.row.ID, nil
}

func (m *memoryInbox) RecordReply(_ context.Context, actor, id value.ID, reply string) (string, error) {
	if actor != m.actor || id != m.row.ID {
		return "", nil
	}
	if m.row.OutreachReply == "" {
		m.row.OutreachReply = reply
	}
	return m.row.OutreachReply, nil
}

func TestOutreachHTTP(t *testing.T) {
	store := &memoryInbox{
		actor: value.ParseID("22222222-2222-4222-8222-222222222222"),
		row: query.Notice{
			ID: value.ParseID("11111111-1111-4111-8111-111111111111"), Type: "operator_contact",
			CaseID: value.ParseID("33333333-3333-4333-8333-333333333333"),
		},
	}
	module := notifications.New(notifications.Dependencies{
		Reader: query.Inbox{Work: func(ctx context.Context, run func(context.Context, query.Reader) error) error {
			return run(ctx, store)
		}},
		Inbox: command.Inbox{Work: func(ctx context.Context, run func(context.Context, command.InboxStore) error) error {
			return run(ctx, store)
		}},
	})
	router := gin.New()
	module.Register(router.Group("/v1"))
	const list = "/v1/notifications"
	detail := list + "/" + store.row.ID.String()
	call := func(method, path, body string, status int, headers ...string) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for _, header := range headers {
			req.Header.Add("X-Animal-SOS-Outreach", header)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("unexpected status or cache policy on %s: %d", path, rec.Code)
		}
		return rec.Body.String()
	}
	for _, headers := range [][]string{nil, {"false"}, {"true", "true"}} {
		if got := call(http.MethodGet, list, "", 200, headers...); got != `{"items":[],"next_cursor":null}` {
			t.Fatal("outreach disclosed without a single opt-in")
		}
	}
	if got := call(http.MethodGet, list, "", 200, "true"); !strings.Contains(got, "operator_contact") || strings.Contains(got, "outreach_reply") {
		t.Fatal("unexpected pending outreach representation")
	}
	for _, invalid := range []string{
		`{}`, `{"reply":null}`, `{"reply":"unknown"}`, `{"reply":"still_active","text":"DEMO"}`,
		`{"reply":"still_active","reply":"need_help"}`, `{"reply":"need_help"}{}`,
	} {
		call(http.MethodPost, detail+"/reply", invalid, 400)
	}
	const reply = `{"reply":"still_active"}`
	call(http.MethodPost, detail+"/reply?x=1", reply, 400)
	call(http.MethodPost, list+"/"+store.actor.String()+"/reply", reply, 404)
	for range 2 {
		if got := call(http.MethodPost, detail+"/reply", reply, 204); got != "" {
			t.Fatal("reply should not return a participant payload")
		}
	}
	if got := call(http.MethodPost, detail+"/reply", `{"reply":"need_help"}`, 409); !strings.Contains(got, "TRANSITION_NOT_ALLOWED") {
		t.Fatal("wrong conflict code")
	}
	for _, path := range []string{detail, list} {
		if got := call(http.MethodGet, path, "", 200, "true"); !strings.Contains(got, `"outreach_reply":"still_active"`) {
			t.Fatal("first reply was lost")
		}
	}
}

func TestNotificationsWithoutDatabase(t *testing.T) {
	id := value.ParseID("11111111-1111-4111-8111-111111111111")
	store := memoryInbox{
		actor: value.ParseID("22222222-2222-4222-8222-222222222222"),
		row: query.Notice{
			ID: id, Type: "account_warning", CreatedAt: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC),
			AccountWarningKey: new("moderation.privacy_warning"),
		},
	}
	module := notifications.New(notifications.Dependencies{Reader: query.Inbox{
		Work: func(ctx context.Context, run func(context.Context, query.Reader) error) error {
			return run(ctx, store)
		},
	}})
	router := gin.New()
	module.Register(router.Group("/v1"))
	item := fmt.Sprintf(`{"id":%q,"type":"account_warning","case_id":null,"report_id":null,"created_at":"2030-01-02T03:04:05Z","read_at":null,"report_reply_key":null,"account_warning_key":"moderation.privacy_warning"}`, id.String())
	for _, tc := range []struct{ endpoint, want string }{
		{"/v1/notifications?limit=1", `{"items":[` + item + `],"next_cursor":null}`},
		{"/v1/notifications/" + id.String(), item},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.endpoint, nil))
		if rec.Code != http.StatusOK || rec.Body.String() != tc.want || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("driver-free inbox response changed for %s", tc.endpoint)
		}
	}
}
