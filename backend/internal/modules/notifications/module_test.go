package notifications_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications"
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

func (m memoryInbox) List(_ context.Context, actor value.ID, _ query.Position, _ int) ([]query.Notice, error) {
	if actor != m.actor {
		return nil, identity.ErrRequired
	}
	return []query.Notice{m.row}, nil
}

func (m memoryInbox) Detail(_ context.Context, actor, id value.ID, _ bool) (*query.Notice, error) {
	if actor == m.actor && id == m.row.ID {
		return &m.row, nil
	}
	return nil, nil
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
