package object

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/local"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
)

const storageSizeLimit = domain.MaxUploadBytes

var errObjectRequest = errors.New("invalid private object request")

func boundedRead(r io.Reader, limit int64) ([]byte, error) {
	if limit < 0 || limit > storageSizeLimit {
		return nil, errObjectRequest
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(data)) > limit {
		return nil, contract.ErrObjectTooLarge
	}
	return data, err
}

func validOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
		(u.Path == "" || u.Path == "/") && !u.ForceQuery && u.RawQuery == "" && u.Fragment == ""
}

// LocalStore is a development adapter shared by the API, upload server and worker.
// Only the upload server binds the gateway to its own HTTPS origin.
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
	if !domain.ValidUpload(key, mime, size) || expires <= time.Now().Unix() {
		return "", errObjectRequest
	}
	query := url.Values{
		"expires": {strconv.FormatInt(expires, 10)},
		"sig":     {hex.EncodeToString(s.signature(key, mime, size, expires))},
	}
	return s.uploadBase + "/upload/" + key + "?" + query.Encode(), nil
}

const readTTL = domain.ReadTTL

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
	if domain.DerivativeLimit(key) == 0 || expires <= now.Unix() || expiresAt.After(now.Add(readTTL)) {
		return "", errObjectRequest
	}
	query := url.Values{"expires": {strconv.FormatInt(expires, 10)}, "sig": {hex.EncodeToString(s.readSignature(key, expires))}}
	return s.uploadBase + "/download/" + key + "?" + query.Encode(), nil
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
	if !domain.ValidObjectKey(key) {
		return nil, errObjectRequest
	}
	f, err := os.Open(s.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, contract.ErrObjectMissing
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
			case err == nil || errors.Is(err, contract.ErrObjectTooLarge):
				return contract.ErrObjectConflict
			case !errors.Is(err, contract.ErrObjectMissing):
				return err
			}
		}
		staging := path + ".part"
		defer os.Remove(staging)
		if err := os.WriteFile(staging, data, 0600); err != nil {
			return err
		}
		if uploadExpiry != 0 && uploadExpiry <= time.Now().Unix() {
			return local.ErrForbidden
		}
		return os.Rename(staging, path)
	})
}

func (s *LocalStore) PutImmutable(ctx context.Context, key, mime string, data []byte) error {
	if !domain.ValidObjectKey(key) || strings.HasPrefix(key, "quarantine/") || mime == "" {
		return errObjectRequest
	}
	if int64(len(data)) > storageSizeLimit {
		return contract.ErrObjectTooLarge
	}
	return s.write(ctx, key, data, 0)
}

func (s *LocalStore) Delete(ctx context.Context, key string) error {
	if !domain.ValidObjectKey(key) {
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

func (s *LocalStore) Gateway() local.Gateway {
	return local.Gateway{Now: time.Now, ReadMAC: s.readSignature, WriteMAC: s.signature, Read: s.Read, Write: s.write, Slots: s.uploadSlots}
}
