package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/localtls"
)

func RunMediaUpload(args []string, stderr io.Writer) int {
	if err := mediaUpload(args); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func mediaUpload(args []string) error {
	if err := config.CheckLocalUpload(); err != nil {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "init":
		if err := localtls.Init(); err != nil {
			return errors.New("could not initialize local media TLS")
		}
	case len(args) == 1 && args[0] == "healthcheck":
		return localtls.Healthcheck()
	case len(args) == 0:
		return serveUpload()
	default:
		return errors.New("unsupported local media command")
	}
	return nil
}

func serveUpload() error {
	store, err := LocalMediaStoreFromEnv()
	if err != nil {
		return errors.New("local media upload storage is unavailable")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
	gateway := media.Gateway(store)
	mux.Handle("/download/", gateway.DownloadHandler())
	mux.Handle("/", gateway.UploadHandler())
	server := &http.Server{
		Addr:              ":8443",
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      25 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    8 << 10,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServeTLS(localtls.CertificatePath, localtls.PrivateKeyPath) }()
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if server.Shutdown(shutdown) != nil {
			return errors.New("local media upload could not shut down cleanly")
		}
	case <-done:
		return errors.New("local media upload listener failed")
	}
	return nil
}
