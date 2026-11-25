// media-upload serves the local private quarantine's signed PUT entry point.
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform"
)

const (
	certificatePath = "/run/media-tls/server.pem"
	privateKeyPath  = "/run/media-tls/server-key.pem"
	trustPath       = "/run/media-trust/ca.pem"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if os.Getenv("APP_ENV") != "dev" {
		return errors.New("the local media upload listener requires APP_ENV=dev")
	}
	switch {
	case len(os.Args) == 2 && os.Args[1] == "init":
		if err := initTLS(); err != nil {
			return errors.New("could not initialize local media TLS")
		}
	case len(os.Args) == 2 && os.Args[1] == "healthcheck":
		return healthcheck()
	case len(os.Args) == 1:
		return serve()
	default:
		return errors.New("unsupported local media command")
	}
	return nil
}

func serve() error {
	store, err := platform.LocalMediaStoreFromEnv()
	if err != nil {
		return errors.New("local media upload storage is unavailable")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/download/", store.DownloadHandler())
	mux.Handle("/", store.UploadHandler())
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
	go func() { done <- server.ListenAndServeTLS(certificatePath, privateKeyPath) }()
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

func healthcheck() error {
	pool := x509.NewCertPool()
	pemBytes, err := os.ReadFile(trustPath)
	if err != nil || !pool.AppendCertsFromPEM(pemBytes) {
		return errors.New("local media upload trust is unavailable")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	response, err := client.Get("https://localhost:8443/healthz")
	if err != nil {
		return errors.New("local media upload is unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return errors.New("local media upload is unavailable")
	}
	return nil
}

func initTLS() error {
	if pair, err := tls.LoadX509KeyPair(certificatePath, privateKeyPath); err == nil && pair.Leaf != nil {
		roots := x509.NewCertPool()
		if root, err := os.ReadFile(trustPath); err == nil && roots.AppendCertsFromPEM(root) {
			if _, err := pair.Leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "media-store"}); err == nil {
				return nil
			}
		}
	}

	now := time.Now().UTC()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	ca := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "Animal SOS Local Media CA"},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := makeCertificate(ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}

	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	host := &x509.Certificate{
		Subject:     pkix.Name{CommonName: "Animal SOS Local Media"},
		NotBefore:   ca.NotBefore,
		NotAfter:    ca.NotAfter,
		DNSNames:    []string{"media-store", "localhost"},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	hostDER, err := makeCertificate(host, ca, &serverKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(serverKey)
	if err != nil {
		return err
	}
	for _, file := range []struct {
		path, label string
		data        []byte
		mode        os.FileMode
	}{
		{certificatePath, "CERTIFICATE", hostDER, 0o444},
		{privateKeyPath, "PRIVATE KEY", keyDER, 0o400},
		{trustPath, "CERTIFICATE", caDER, 0o444},
	} {
		if err := os.WriteFile(file.path, pem.EncodeToMemory(&pem.Block{Type: file.label, Bytes: file.data}), file.mode); err != nil {
			return err
		}
		if err := os.Chown(file.path, 65532, 65532); err != nil {
			return err
		}
	}
	return nil
}

func makeCertificate(cert, issuer *x509.Certificate, public *ecdsa.PublicKey, signer *ecdsa.PrivateKey) ([]byte, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	cert.SerialNumber = serial.Add(serial, big.NewInt(1))
	return x509.CreateCertificate(rand.Reader, cert, issuer, public, signer)
}
