package contract

import (
	"context"
	"errors"
	"time"
)

var (
	ErrObjectMissing  = errors.New("private object missing")
	ErrObjectTooLarge = errors.New("private object exceeds byte limit")
	ErrObjectConflict = errors.New("private object already exists with different bytes")
)

type Reader interface {
	Read(ctx context.Context, key string, maxBytes int64) ([]byte, error)
}

// ObjectStore exposes no listing or public read capability.
type ObjectStore interface {
	SignUpload(ctx context.Context, key, mime string, size int64, expiresAt time.Time) (string, error)
	SignRead(ctx context.Context, derivative string, expiresAt time.Time) (string, error)
	Read(ctx context.Context, key string, maxBytes int64) ([]byte, error)
	PutImmutable(ctx context.Context, key, mime string, data []byte) error
	Delete(ctx context.Context, key string) error
}
