package object

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/transport/http"
)

func testLocalStore(t *testing.T) *LocalStore {
	t.Helper()
	s, err := NewLocalStore(t.TempDir(), "https://upload.example.invalid", [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLocalSignedUpload(t *testing.T) {
	ctx := context.Background()
	store := testLocalStore(t)
	server := httptest.NewTLSServer(transport.Gateway{Local: store.Gateway()}.UploadHandler())
	t.Cleanup(server.Close)
	api, err := NewLocalStore(store.root, server.URL, store.signingKey)
	if err != nil {
		t.Fatal(err)
	}
	const key = "quarantine/DEMO-upload"
	const snapshot = "snapshot/DEMO-completed"
	url, err := api.SignUpload(ctx, key, "image/jpeg", 4, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	put := func(data string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPut, url, strings.NewReader(data))
		if err != nil {
			t.Fatal("invalid upload request")
		}
		req.Header.Set("Content-Type", "image/jpeg")
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal("local HTTPS exchange failed")
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatal(resp.StatusCode)
		}
	}
	put("DEMO")
	first, err := api.Read(ctx, key, 4)
	if err != nil || string(first) != "DEMO" {
		t.Fatal("uploaded bytes missing")
	}
	if err := api.PutImmutable(ctx, snapshot, "image/jpeg", first); err != nil {
		t.Fatal(err)
	}
	put("NEXT")
	for k, want := range map[string]string{key: "NEXT", snapshot: "DEMO"} {
		got, err := store.Read(ctx, k, 4)
		if err != nil || string(got) != want {
			t.Fatalf("unexpected private contents for synthetic object %s", k)
		}
	}
	if _, err := store.Read(ctx, key, 3); !errors.Is(err, contract.ErrObjectTooLarge) {
		t.Fatal("missing read bound")
	}
	if err := store.PutImmutable(ctx, snapshot, "image/jpeg", first); err != nil {
		t.Fatal(err)
	}
	if err := store.PutImmutable(ctx, snapshot, "image/jpeg", []byte("X")); !errors.Is(err, contract.ErrObjectConflict) {
		t.Fatal("different bytes replaced immutable object")
	}
	// Simulate a process killed midway through its file commit.
	if err := os.WriteFile(store.path(key)+".part", first, 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.Delete(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(store.path(key) + ".part"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("staging bytes survived cleanup")
	}
	if _, err := store.Read(ctx, key, 4); !errors.Is(err, contract.ErrObjectMissing) {
		t.Fatal("source survived cleanup")
	}
}

func TestLocalUploadAuthorization(t *testing.T) {
	const key = "quarantine/DEMO"
	s := testLocalStore(t)
	ctx := context.Background()
	raw, err := s.SignUpload(ctx, key, "image/png", 4, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal("invalid URL")
	}
	for _, tc := range []struct {
		name   string
		alter  func(*http.Request)
		status int
	}{
		{"wrong method", func(r *http.Request) { r.Method = "GET" }, 405},
		{"plaintext", func(r *http.Request) { r.TLS = nil }, 403},
		{"wrong type", func(r *http.Request) { r.Header.Set("Content-Type", "image/jpeg") }, 403},
		{"duplicate type", func(r *http.Request) { r.Header.Add("Content-Type", "image/png") }, 403},
		{"different size", func(r *http.Request) { r.ContentLength++ }, 403},
		{"unknown size", func(r *http.Request) { r.ContentLength = -1 }, 403},
		{"modified object", func(r *http.Request) { r.URL.Path += "1" }, 403},
		{"duplicate signature", func(r *http.Request) { r.URL.RawQuery += "&sig=0" }, 403},
		{"omitted signature", func(r *http.Request) { r.URL.RawQuery = "" }, 403},
		{"short payload", func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader("X")) }, 400},
		{"long payload", func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader("EXTRA")) }, 400},
		{"expired", func(r *http.Request) {
			expiry := time.Now().Add(-time.Second).Unix()
			q := r.URL.Query()
			q.Set("expires", strconv.FormatInt(expiry, 10))
			q.Set("sig", hex.EncodeToString(s.signature(key, "image/png", 4, expiry)))
			r.URL.RawQuery = q.Encode()
		}, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("PUT", parsed.String(), strings.NewReader("DEMO"))
			req.Header.Set("Content-Type", "image/png")
			tc.alter(req)
			w := httptest.NewRecorder()
			transport.Gateway{Local: s.Gateway()}.UploadHandler().ServeHTTP(w, req)
			if w.Code != tc.status || w.Body.Len() != 0 {
				t.Fatalf("unexpected response status %d or body", w.Code)
			}
		})
	}
	if _, err := s.Read(ctx, key, 4); !errors.Is(err, contract.ErrObjectMissing) {
		t.Fatal("a rejected request wrote an object")
	}
	for _, key := range []string{"final/DEMO", "../quarantine/DEMO", "quarantine/../DEMO", "quarantine//DEMO", "quarantine/DEMO?token"} {
		if _, err := s.SignUpload(ctx, key, "image/png", 4, time.Now().Add(time.Minute)); err == nil {
			t.Fatal("invalid key accepted")
		}
	}
	if _, err := s.SignUpload(ctx, key, "image/png", storageSizeLimit+1, time.Now().Add(time.Minute)); err == nil {
		t.Fatal("oversized reservation accepted")
	}
}

func TestLocalConcurrentImmutable(t *testing.T) {
	s := testLocalStore(t)
	ctx := context.Background()
	const key = "processed/DEMO"
	const writers = 12
	start := make(chan struct{})
	results := make(chan error, writers)
	for i := range writers {
		go func() {
			<-start
			results <- s.PutImmutable(ctx, key, "image/jpeg", bytes.Repeat([]byte{byte(i)}, 512))
		}()
	}
	close(start)
	success := 0
	for range writers {
		if err := <-results; err == nil {
			success++
		} else if !errors.Is(err, contract.ErrObjectConflict) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("%d competing writes succeeded", success)
	}
}

func TestLocalSignedRead(t *testing.T) {
	s := testLocalStore(t)
	ctx := context.Background()
	const key = "preview/DEMO-read"
	if err := s.PutImmutable(ctx, key, "image/jpeg", []byte("DEMO")); err != nil {
		t.Fatal(err)
	}
	raw, err := s.SignRead(ctx, key, time.Now().Add(readTTL))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*http.Request)
		status int
	}{
		{"valid", func(*http.Request) {}, 200},
		{"no TLS", func(r *http.Request) { r.TLS = nil }, 403},
		{"other rendition", func(r *http.Request) { r.URL.Path = "/download/processed/DEMO-read" }, 403},
		{"other object", func(r *http.Request) { r.URL.Path += "1" }, 403},
		{"wrong method", func(r *http.Request) { r.Method = "PUT" }, 405},
		{"duplicate signature", func(r *http.Request) { r.URL.RawQuery += "&sig=0" }, 403},
		{"expired", func(r *http.Request) {
			exp := time.Now().Add(-time.Second).Unix()
			q := r.URL.Query()
			q.Set("expires", strconv.FormatInt(exp, 10))
			q.Set("sig", hex.EncodeToString(s.readSignature(key, exp)))
			r.URL.RawQuery = q.Encode()
		}, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, raw, nil)
			tc.change(r)
			w := httptest.NewRecorder()
			transport.Gateway{Local: s.Gateway()}.DownloadHandler().ServeHTTP(w, r)
			if w.Code != tc.status || w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("unexpected response status or cache policy: %d", w.Code)
			}
			if tc.status == 200 {
				if w.Header().Get("Content-Type") != "image/jpeg" || w.Body.String() != "DEMO" {
					t.Fatal("wrong derivative")
				}
			} else if w.Body.Len() != 0 {
				t.Fatal("rejected request returned bytes")
			}
		})
	}
}

func TestReadSignersRestrictScopeAndExpiry(t *testing.T) {
	r2, err := NewR2Store("https://store.example.invalid", "demo-bucket", "DEMO", "DEMO-only")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []contract.ObjectStore{testLocalStore(t), r2} {
		for _, key := range []string{"accepted/DEMO", "quarantine/DEMO", "preview/../accepted", "processed/DEMO/part"} {
			if _, err := s.SignRead(context.Background(), key, time.Now().Add(readTTL)); err == nil {
				t.Fatal("signed an invalid namespace")
			}
		}
		for _, ttl := range []time.Duration{-time.Second, readTTL + time.Second} {
			if _, err := s.SignRead(context.Background(), "processed/DEMO", time.Now().Add(ttl)); err == nil {
				t.Fatal("signed an invalid expiry")
			}
		}
	}
}

func TestR2SignedRead(t *testing.T) {
	s, err := NewR2Store("https://store.example.invalid", "demo-bucket", "DEMO", "DEMO-only")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.SignRead(context.Background(), "processed/DEMO", time.Now().Add(readTTL))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal("invalid presigned GET")
	}
	q := u.Query()
	ttl, _ := strconv.Atoi(q.Get("X-Amz-Expires"))
	if u.Scheme != "https" || u.Host != "store.example.invalid" || u.Path != "/demo-bucket/processed/DEMO" ||
		q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" || len(q.Get("X-Amz-Signature")) != 64 || ttl < 1 || ttl > 60 ||
		q.Get("response-cache-control") != "private, no-store" || q.Get("response-content-type") != "image/jpeg" {
		t.Fatal("incorrect R2 GET rendition, cache policy or expiry")
	}
}
