package application

import (
	"context"

	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type MediaStore interface {
	ChangeStore
	ConsumeGrant(ctx context.Context, digest []byte) error
	CountMediaGrants(ctx context.Context, id value.ID) (int, error)
	InsertMediaGrant(ctx context.Context, p InsertMediaGrantParams) error
	MediaGrant(ctx context.Context, digest []byte, id value.ID, mediaID value.ID) (MediaGrantResult, error)
	MediaTarget(ctx context.Context, p MediaTargetParams) (MediaTargetResult, error)
	VerifyGrant(ctx context.Context, digest []byte, id value.ID, mediaID value.ID) (bool, error)
}

type Media struct {
	Access
	Work   Work[MediaStore]
	Reader media.Reader
	Token  func() string
}
