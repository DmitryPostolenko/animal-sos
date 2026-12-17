package media_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type memoryRemoval struct {
	actor, locked, removed value.ID
}

func (m *memoryRemoval) Session(_ context.Context, c identity.Credentials) (identity.Session, error) {
	if c.Token() == "" {
		return identity.Session{}, identity.ErrRequired
	}
	return identity.Session{Account: m.actor, Family: m.actor}, nil
}

func (m *memoryRemoval) LockDeletion(_ context.Context, id, actor value.ID) (string, error) {
	if actor != m.actor {
		return "", identity.ErrRequired
	}
	m.locked = id
	return "ready", nil
}

func (m *memoryRemoval) Delete(_ context.Context, id value.ID) error {
	m.removed = id
	return nil
}

func TestMediaWithoutDatabase(t *testing.T) {
	store, err := media.NewLocalStore(t.TempDir(), "https://demo.invalid", [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	id := value.ParseID("11111111-1111-4111-8111-111111111111")
	for _, tc := range []struct {
		enabled bool
		status  int
	}{{false, http.StatusForbidden}, {true, http.StatusNoContent}} {
		r := &memoryRemoval{actor: value.ParseID("22222222-2222-4222-8222-222222222222")}
		calls := 0
		module := media.New(media.Work{Deletions: func(ctx context.Context, run func(context.Context, command.Deletions) error) error {
			calls++
			return run(ctx, r)
		}}, store, [32]byte{2}, tc.enabled)
		router := gin.New()
		module.Register(router.Group("/api/v1"))
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/media/"+id.String(), nil)
		req.Header.Set("Authorization", "Bearer "+strings.Repeat("a", 43))
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		if resp.Code != tc.status || calls != 1 || r.locked != id || (tc.enabled && r.removed != id) || (!tc.enabled && r.removed.Valid) {
			t.Fatalf("write flag=%t: status=%d, work=%d, locked=%v, deleted=%v", tc.enabled, resp.Code, calls, r.locked, r.removed)
		}
	}
}

type emptyQueue struct {
	job.Queue
	claimed bool
}

func (q *emptyQueue) Claim(context.Context) (*job.Task, error) {
	q.claimed = true
	return nil, nil
}

func TestMediaWorkerWithoutDatabase(t *testing.T) {
	store, err := media.NewLocalStore(t.TempDir(), "https://demo.invalid", [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	q := &emptyQueue{}
	worker := media.NewWorker(media.WorkerWork{Process: func(ctx context.Context, run func(context.Context, job.Queue) error) error {
		return run(ctx, q)
	}}, store, nil)
	if worked, err := worker.Process.Next(t.Context()); err != nil || worked || !q.claimed {
		t.Fatalf("empty queue: worked=%t, claimed=%t, err=%v", worked, q.claimed, err)
	}
}
