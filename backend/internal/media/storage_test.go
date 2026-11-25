package media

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
	server := httptest.NewTLSServer(store.UploadHandler())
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
	if _, err := store.Read(ctx, key, 3); !errors.Is(err, ErrObjectTooLarge) {
		t.Fatal("missing read bound")
	}
	if err := store.PutImmutable(ctx, snapshot, "image/jpeg", first); err != nil {
		t.Fatal(err)
	}
	if err := store.PutImmutable(ctx, snapshot, "image/jpeg", []byte("X")); !errors.Is(err, ErrObjectConflict) {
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
	if _, err := store.Read(ctx, key, 4); !errors.Is(err, ErrObjectMissing) {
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
			s.UploadHandler().ServeHTTP(w, req)
			if w.Code != tc.status || w.Body.Len() != 0 {
				t.Fatalf("unexpected response status %d or body", w.Code)
			}
		})
	}
	if _, err := s.Read(ctx, key, 4); !errors.Is(err, ErrObjectMissing) {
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
		} else if !errors.Is(err, ErrObjectConflict) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("%d competing writes succeeded", success)
	}
}
