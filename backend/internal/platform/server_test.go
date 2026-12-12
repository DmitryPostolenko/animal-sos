package platform

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeJoinsJobsBeforeReturn(t *testing.T) {
	for _, failed := range []bool{false, true} {
		name := "shutdown"
		if failed {
			name = "listener failure"
		}
		t.Run(name, func(t *testing.T) {
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			started := make(chan struct{})
			stopped := make(chan struct{})
			job := func(ctx context.Context) { close(started); <-ctx.Done(); close(stopped) }
			done := make(chan error, 1)
			go func() {
				done <- serve(ctx, listener, &http.Server{}, slog.New(slog.NewTextHandler(io.Discard, nil)), job)
			}()
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("job did not start")
			}
			if failed {
				listener.Close()
			} else {
				cancel()
			}
			select {
			case err := <-done:
				if (err != nil) != failed {
					t.Fatalf("unexpected serve result %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("server did not stop")
			}
			select {
			case <-stopped:
			default:
				t.Fatal("server returned with a running job")
			}
		})
	}
}
