package media

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

var (
	ErrObjectMissing  = errors.New("private object missing")
	ErrObjectTooLarge = errors.New("private object exceeds byte limit")
	ErrObjectConflict = errors.New("private object already exists with different bytes")
	errObjectRequest  = errors.New("invalid private object request")
)

// ObjectStore exposes no listing or public read capability.
type ObjectStore interface {
	SignUpload(ctx context.Context, key, mime string, size int64, expiresAt time.Time) (string, error)
	SignRead(ctx context.Context, derivative string, expiresAt time.Time) (string, error)
	Read(ctx context.Context, key string, maxBytes int64) ([]byte, error)
	PutImmutable(ctx context.Context, key, mime string, data []byte) error
	Delete(ctx context.Context, key string) error
}

const storageSizeLimit int64 = 10 << 20

var objectSegment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func validObjectKey(key string) bool {
	if len(key) == 0 || len(key) > 512 {
		return false
	}
	for _, segment := range strings.Split(key, "/") {
		if !objectSegment.MatchString(segment) {
			return false
		}
	}
	return true
}

func validUpload(key, mime string, size int64) bool {
	return validObjectKey(key) && strings.HasPrefix(key, "quarantine/") &&
		(mime == "image/jpeg" || mime == "image/png") && size > 0 && size <= storageSizeLimit
}

func boundedRead(r io.Reader, limit int64) ([]byte, error) {
	if limit < 0 || limit > storageSizeLimit {
		return nil, errObjectRequest
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(data)) > limit {
		return nil, ErrObjectTooLarge
	}
	return data, err
}

func validOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
		(u.Path == "" || u.Path == "/") && !u.ForceQuery && u.RawQuery == "" && u.Fragment == ""
}

// LocalStore is a development adapter shared by the API, upload server and worker.
// Only the upload server exposes UploadHandler. Its HTTPS origin is configured independently.
type LocalStore struct {
	root        string
	uploadBase  string
	signingKey  [32]byte
	uploadSlots chan struct{}
}

func NewLocalStore(root, uploadBase string, signingKey [32]byte) (*LocalStore, error) {
	if root == "" || !validOrigin(uploadBase) || signingKey == [32]byte{} {
		return nil, errObjectRequest
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	return &LocalStore{root: root, uploadBase: strings.TrimSuffix(uploadBase, "/"), signingKey: signingKey, uploadSlots: make(chan struct{}, 2)}, nil
}

func (s *LocalStore) signature(key, mime string, size, expires int64) []byte {
	mac := hmac.New(sha256.New, s.signingKey[:])
	fmt.Fprintf(mac, "PUT\n%s\n%s\n%d\n%d", key, mime, size, expires)
	return mac.Sum(nil)
}

func (s *LocalStore) SignUpload(ctx context.Context, key, mime string, size int64, expiresAt time.Time) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	expires := expiresAt.Unix()
	if !validUpload(key, mime, size) || expires <= time.Now().Unix() {
		return "", errObjectRequest
	}
	query := url.Values{
		"expires": {strconv.FormatInt(expires, 10)},
		"sig":     {hex.EncodeToString(s.signature(key, mime, size, expires))},
	}
	return s.uploadBase + "/upload/" + key + "?" + query.Encode(), nil
}

const readTTL = time.Minute

// Only verified worker renditions can enter the signed GET namespace.
func derivativeLimit(key string) int64 {
	kind, id, ok := strings.Cut(key, "/")
	if !ok || !objectSegment.MatchString(id) || !validObjectKey(key) {
		return 0
	}
	switch kind {
	case "preview":
		return previewLimit
	case "processed":
		return processedLimit
	}
	return 0
}

func (s *LocalStore) readSignature(key string, expires int64) []byte {
	mac := hmac.New(sha256.New, s.signingKey[:])
	fmt.Fprintf(mac, "GET\n%s\n%d", key, expires)
	return mac.Sum(nil)
}

func (s *LocalStore) SignRead(ctx context.Context, key string, expiresAt time.Time) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	now := time.Now()
	expires := expiresAt.Unix()
	if derivativeLimit(key) == 0 || expires <= now.Unix() || expiresAt.After(now.Add(readTTL)) {
		return "", errObjectRequest
	}
	query := url.Values{"expires": {strconv.FormatInt(expires, 10)}, "sig": {hex.EncodeToString(s.readSignature(key, expires))}}
	return s.uploadBase + "/download/" + key + "?" + query.Encode(), nil
}

func (s *LocalStore) DownloadHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		key, found := strings.CutPrefix(r.URL.Path, "/download/")
		limit := derivativeLimit(key)
		query, queryErr := url.ParseQuery(r.URL.RawQuery)
		expires, err := strconv.ParseInt(query.Get("expires"), 10, 64)
		sig, sigErr := hex.DecodeString(query.Get("sig"))
		now := time.Now()
		if r.TLS == nil || !found || limit == 0 || queryErr != nil || len(query) != 2 || len(query["expires"]) != 1 || len(query["sig"]) != 1 || err != nil || sigErr != nil || expires <= now.Unix() || expires > now.Add(readTTL).Unix() || !hmac.Equal(s.readSignature(key, expires), sig) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		data, err := s.Read(r.Context(), key, limit)
		if errors.Is(err, ErrObjectMissing) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	})
}

func (s *LocalStore) UploadHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		key, found := strings.CutPrefix(r.URL.Path, "/upload/")
		size, mime := r.ContentLength, r.Header.Get("Content-Type")
		query := r.URL.Query()
		expires, err := strconv.ParseInt(query.Get("expires"), 10, 64)
		sig, sigErr := hex.DecodeString(query.Get("sig"))
		if r.TLS == nil || !found || !validUpload(key, mime, size) || len(r.Header.Values("Content-Type")) != 1 ||
			len(query) != 2 || len(query["expires"]) != 1 || len(query["sig"]) != 1 ||
			err != nil || sigErr != nil || expires <= time.Now().Unix() ||
			!hmac.Equal(s.signature(key, mime, size, expires), sig) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// Each active request buffers at most one source image before its local commit.
		select {
		case s.uploadSlots <- struct{}{}:
			defer func() { <-s.uploadSlots }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		data, err := boundedRead(r.Body, size)
		if err != nil || int64(len(data)) != size {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := s.write(r.Context(), key, data, expires); err != nil {
			if errors.Is(err, errObjectRequest) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *LocalStore) path(key string) string {
	// A flat, private namespace also keeps paths short and prevents empty directories after cleanup.
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(s.root, hex.EncodeToString(sum[:]))
}

func (s *LocalStore) Read(ctx context.Context, key string, maxBytes int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validObjectKey(key) {
		return nil, errObjectRequest
	}
	f, err := os.Open(s.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrObjectMissing
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return boundedRead(f, maxBytes)
}

// The directory lock serializes local commits/deletes across processes. Each key has
// one known staging path so TTL cleanup can also remove a file left by a killed writer.
func (s *LocalStore) locked(ctx context.Context, action func() error) error {
	dir, err := os.Open(s.root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return action()
}

func (s *LocalStore) write(ctx context.Context, key string, data []byte, uploadExpiry int64) error {
	return s.locked(ctx, func() error {
		path := s.path(key)
		if uploadExpiry == 0 {
			found, err := s.Read(ctx, key, int64(len(data)))
			switch {
			case err == nil && bytes.Equal(found, data):
				return nil
			case err == nil || errors.Is(err, ErrObjectTooLarge):
				return ErrObjectConflict
			case !errors.Is(err, ErrObjectMissing):
				return err
			}
		}
		staging := path + ".part"
		defer os.Remove(staging)
		if err := os.WriteFile(staging, data, 0600); err != nil {
			return err
		}
		if uploadExpiry != 0 && uploadExpiry <= time.Now().Unix() {
			return errObjectRequest
		}
		return os.Rename(staging, path)
	})
}

func (s *LocalStore) PutImmutable(ctx context.Context, key, mime string, data []byte) error {
	if !validObjectKey(key) || strings.HasPrefix(key, "quarantine/") || mime == "" {
		return errObjectRequest
	}
	if int64(len(data)) > storageSizeLimit {
		return ErrObjectTooLarge
	}
	return s.write(ctx, key, data, 0)
}

func (s *LocalStore) Delete(ctx context.Context, key string) error {
	if !validObjectKey(key) {
		return errObjectRequest
	}
	return s.locked(ctx, func() error {
		path := s.path(key)
		for _, name := range []string{path, path + ".part"} {
			if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	})
}
