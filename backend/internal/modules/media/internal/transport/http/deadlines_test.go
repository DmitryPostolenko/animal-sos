package transport

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type mediaFixture struct{ id value.ID }

func (f mediaFixture) Session(context.Context, identity.Credentials) (identity.Session, error) {
	return identity.Session{Account: f.id, Family: f.id}, nil
}

func (mediaFixture) Count(context.Context, []byte) (int, error) { return 0, nil }
func (mediaFixture) Reserve(context.Context, []byte) error      { return nil }
func (mediaFixture) Quota(context.Context, value.ID) (int, int64, error) {
	return 0, 0, nil
}
func (mediaFixture) Inspect(context.Context, value.ID, value.ID) (command.Snapshot, error) {
	return command.Snapshot{Source: command.Source{Raw: "quarantine/demo", Size: 1}, Active: true, Live: true}, nil
}
func (mediaFixture) Conflicts(context.Context, value.ID, []byte, value.ID) (bool, error) {
	return false, nil
}
func (mediaFixture) Recorded(context.Context, value.ID, []byte, value.ID) (bool, error) {
	return false, nil
}
func (mediaFixture) Record(context.Context, value.ID, []byte, value.ID) error { return nil }
func (mediaFixture) Stage(context.Context, string, value.ID, value.ID) error  { return nil }
func (mediaFixture) Retain(context.Context, string, time.Duration) error      { return nil }
func (f mediaFixture) Attach(context.Context, value.ID, value.ID, command.Source, string) (command.State, error) {
	return command.State{ID: f.id, ProcessingState: "queued", ModerationState: "pending", Sensitivity: "unknown"}, nil
}

func (mediaFixture) Resolve(context.Context, value.ID, value.ID) (application.Derivative, error) {
	return application.Derivative{State: "ready", Stream: true, Preview: "preview/demo"}, nil
}
func (mediaFixture) Rendition(context.Context, value.ID, value.ID, value.ID) (string, error) {
	return "preview", nil
}

func (mediaFixture) Read(context.Context, string, int64) ([]byte, error) {
	return []byte{1}, nil
}

func (mediaFixture) PutImmutable(ctx context.Context, _ string, _ string, _ []byte) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(5250 * time.Millisecond):
		return nil
	}
}

type deadlineWriter struct {
	http.ResponseWriter
	budget time.Duration
}

func (w *deadlineWriter) SetWriteDeadline(deadline time.Time) error {
	w.budget = time.Until(deadline)
	return http.NewResponseController(w.ResponseWriter).SetWriteDeadline(deadline)
}

func TestMediaResponseDeadlines(t *testing.T) {
	f := mediaFixture{id: value.ID{Valid: true, Bytes: [16]byte{1}}}
	h := Handler{
		Complete: command.Complete{
			Enabled: true, Objects: f, NewID: func() value.ID { return f.id },
			Work: func(ctx context.Context, run func(context.Context, command.Completions) error) error {
				return run(ctx, f)
			},
		},
		Stream: query.Stream{
			Objects: f,
			Work: func(ctx context.Context, run func(context.Context, query.Grants) error) error {
				return run(ctx, f)
			},
		},
	}
	router := gin.New()
	h.Register(router.Group("/api/v1"))
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writer := &deadlineWriter{ResponseWriter: w}
		router.ServeHTTP(writer, r)
		want := 50 * time.Second
		if r.Method == http.MethodGet {
			want = 38 * time.Second
		}
		if writer.budget < want-time.Second || writer.budget > want {
			t.Errorf("%s write budget %v, want %v", r.Method, writer.budget, want)
		}
	}))
	// Reproduce the old server limit. The immutable copy exceeds it, and
	// Gin must still deliver the original response without a retry.
	server.Config.WriteTimeout = 5 * time.Second
	server.Start()
	defer server.Close()
	client := server.Client()
	client.Timeout = 15 * time.Second

	t.Run("delayed completion", func(t *testing.T) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/api/v1/uploads/"+f.id.String()+"/complete", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Idempotency-Key", "demo-complete-key")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var got command.State
		if resp.StatusCode != http.StatusAccepted || json.NewDecoder(resp.Body).Decode(&got) != nil ||
			got.ID != f.id || got.ProcessingState != "queued" || got.ModerationState != "pending" || got.Sensitivity != "unknown" {
			t.Fatalf("completion response lost or changed, status %d", resp.StatusCode)
		}
	})

	t.Run("protected stream", func(t *testing.T) {
		resp, err := client.Get(server.URL + "/api/v1/media/" + f.id.String() + "/stream")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" || len(data) != 1 {
			t.Fatalf("stream response lost or changed, status %d", resp.StatusCode)
		}
	})
}
