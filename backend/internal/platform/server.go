package platform

import (
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

const listenAddress = "0.0.0.0:8080"

// Serve starts background tasks only after a successful bind. They must honor
// cancellation and release their connections before the caller closes the pool.
func Serve(ctx context.Context, router http.Handler, logger *slog.Logger, jobs ...func(context.Context)) error {
	server := &http.Server{
		// The default transport logger includes remote addresses and raw panic values.
		ErrorLog:          log.New(io.Discard, "", 0),
		Handler:           router,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		// WriteTimeout starts after headers. Allow the body read, up to
		// ten seconds of JSON work and five seconds to write the response.
		// Media completion and streaming set their own bounded deadlines.
		WriteTimeout:   20 * time.Second,
		IdleTimeout:    30 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	listener, err := net.Listen("tcp4", listenAddress)
	if err != nil {
		return errors.New("failed to listen for HTTP")
	}

	logger.Info("HTTP server started", "address", listenAddress)
	return serve(ctx, listener, server, logger, jobs...)
}

func serve(ctx context.Context, listener net.Listener, server *http.Server, logger *slog.Logger, jobs ...func(context.Context)) error {
	work, stop := context.WithCancel(ctx)
	var workers sync.WaitGroup
	for _, job := range jobs {
		workers.Go(func() { job(work) })
	}
	defer func() { stop(); workers.Wait() }()
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()

	select {
	case <-done:
		return errors.New("HTTP server stopped unexpectedly")
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			server.Close()
			return errors.New("HTTP server shutdown failed")
		}
		logger.Info("HTTP server stopped")
		return nil
	}
}
