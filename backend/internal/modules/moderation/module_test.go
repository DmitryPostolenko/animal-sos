package moderation_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type memoryReports struct {
	id, actor, decision, appeal value.ID
	recorded                    map[string]value.ID
}

func (m memoryReports) Discover(_ context.Context, actor value.ID, cmd application.Command) (application.Target, error) {
	if actor != m.actor {
		return application.Target{}, application.ErrNotFound
	}
	return application.Target{Case: cmd.ID, Peer: actor}, nil
}

func (memoryReports) LockPair(context.Context, value.ID, value.ID) error {
	return errors.New("a reporter's own case must not acquire a peer lock")
}

func (m memoryReports) LockCase(context.Context, application.Target, value.ID) (value.ID, error) {
	return m.id, nil
}

func (memoryReports) CheckGrant(context.Context, application.Target, value.ID, application.Command) error {
	return nil
}

func (m memoryReports) LockDecision(_ context.Context, id, actor value.ID) (value.ID, error) {
	if id == m.id && actor == m.actor {
		return m.decision, nil
	}
	return value.ID{}, application.ErrNotFound
}

func (memoryReports) Previous(context.Context, application.Request) (value.ID, []byte, error) {
	return value.ID{}, nil, nil
}

func (memoryReports) Receipt(context.Context, value.ID, application.Request) (application.Receipt, error) {
	return application.Receipt{}, errors.New("a first submission cannot replay a receipt")
}

func (memoryReports) Limited(context.Context, value.ID) (bool, error) { return false, nil }

func (m memoryReports) Submit(context.Context, application.Request, value.ID, value.ID) (application.Receipt, error) {
	return application.Receipt{ID: m.id, Status: "pending_review"}, nil
}

func (m memoryReports) Appeal(_ context.Context, _ application.Command, decision value.ID) (application.Receipt, error) {
	if decision != m.decision {
		return application.Receipt{}, application.ErrConflict
	}
	return application.Receipt{ID: m.appeal, Status: "pending_review"}, nil
}

func (m memoryReports) Record(_ context.Context, in application.Request, id value.ID) error {
	m.recorded[in.Operation] = id
	return nil
}

func TestModerationWithoutDatabase(t *testing.T) {
	store := memoryReports{
		id:       value.ParseID("11111111-1111-4111-8111-111111111111"),
		actor:    value.ParseID("22222222-2222-4222-8222-222222222222"),
		decision: value.ParseID("33333333-3333-4333-8333-333333333333"),
		appeal:   value.ParseID("44444444-4444-4444-8444-444444444444"),
		recorded: make(map[string]value.ID),
	}
	const token = "DEMO-synthetic-report-route-token-with-no-privilege"
	workCalls := 0
	module := moderation.New(application.Reports{
		Key: [32]byte{1},
		Work: func(ctx context.Context, c identity.Credentials, apply func(context.Context, value.ID, application.Repository) error) error {
			if c.Token() != token {
				return application.ErrNotFound
			}
			workCalls++
			return apply(ctx, store.actor, store)
		},
	})
	api := gin.New()
	module.Register(api.Group("/v1"))
	for _, test := range []struct {
		op, path, body, status string
		id                     value.ID
	}{
		{"submit", "/reports", fmt.Sprintf(`{"target_type":"case","target_id":%q,"reason":"other"}`, store.id.String()), "pending_review", store.id},
		{"appeal", "/reports/" + store.id.String() + "/appeal", `{"explanation":"DEMO appeal grounds"}`, "pending_review", store.appeal},
	} {
		t.Run(test.op, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1"+test.path, strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Idempotency-Key", "DEMO-moderation-"+test.op)
			response := httptest.NewRecorder()
			api.ServeHTTP(response, req)
			want := fmt.Sprintf(`{"id":%q,"status":%q}`, test.id.String(), test.status)
			if response.Code != http.StatusCreated || response.Header().Get("Cache-Control") != "private, no-store" ||
				response.Body.String() != want || store.recorded[test.op] != test.id {
				t.Fatalf("driver-free receipt: status %d, body %s, stored ID %v", response.Code, response.Body, store.recorded[test.op])
			}
		})
	}
	if workCalls != 2 {
		t.Fatalf("application work unit calls: got %d, want 2", workCalls)
	}
}
