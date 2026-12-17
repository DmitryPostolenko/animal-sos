package object

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestR2PrivateProtocol(t *testing.T) {
	const bucket = "demo-bucket"
	const key = "snapshot/DEMO"
	var current []byte
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+bucket+"/"+key || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			t.Error("SDK request missing private path or SigV4 authorization")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get("If-None-Match") != "*" || r.Header.Get("Content-Type") != "image/jpeg" {
				t.Error("immutable write missing precondition or MIME")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if current != nil {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			var err error
			current, err = io.ReadAll(r.Body)
			if err != nil {
				t.Error("SDK wrote incomplete payload")
			}
		case http.MethodGet:
			if current == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(current)
		case http.MethodDelete:
			current = nil
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	server := httptest.NewTLSServer(handler)
	defer server.Close()
	store, err := NewR2Store(server.URL, bucket, "DEMO-ID", "DEMO-only-key")
	if err != nil {
		t.Fatal(err)
	}
	opts := store.client.Options()
	opts.HTTPClient = server.Client()
	store.client = s3.New(opts)
	store.signer = s3.NewPresignClient(store.client)
	ctx := context.Background()
	raw, err := store.SignUpload(ctx, "quarantine/DEMO", "image/png", 37, time.Now().Add(5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal("unparseable signed URL")
	}
	q := u.Query()
	ttl, _ := strconv.Atoi(q.Get("X-Amz-Expires"))
	if u.Scheme != "https" || u.Host != strings.TrimPrefix(server.URL, "https://") || u.Path != "/"+bucket+"/quarantine/DEMO" ||
		q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" || q.Get("X-Amz-SignedHeaders") != "content-length;content-type;host" ||
		len(q.Get("X-Amz-Signature")) != 64 || ttl < 295 || ttl > 300 {
		t.Error("presigned URL is missing its expected scope, SigV4 parameters or TTL")
	}
	const mime = "image/jpeg"
	if err := store.PutImmutable(ctx, key, mime, []byte("DEMO")); err != nil {
		t.Fatal(err)
	}
	if err := store.PutImmutable(ctx, key, mime, []byte("DEMO")); err != nil {
		t.Fatal(err)
	}
	if err := store.PutImmutable(ctx, key, mime, []byte("NEXT")); !errors.Is(err, contract.ErrObjectConflict) {
		t.Fatal("provider precondition did not preserve first writer")
	}
	if data, err := store.Read(ctx, key, 4); err != nil || !bytes.Equal(data, []byte("DEMO")) {
		t.Fatal("accepted immutable object changed")
	}
	if _, err := store.Read(ctx, key, 1); !errors.Is(err, contract.ErrObjectTooLarge) {
		t.Fatal("provider read exceeded limit")
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(ctx, key, 4); !errors.Is(err, contract.ErrObjectMissing) {
		t.Fatal("missing provider object not recognized")
	}
}
