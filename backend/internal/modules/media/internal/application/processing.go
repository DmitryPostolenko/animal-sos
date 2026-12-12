package application

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
)

type ObjectStore interface {
	Read(ctx context.Context, key string, maxBytes int64) ([]byte, error)
	PutImmutable(ctx context.Context, key, mime string, data []byte) error
}

type Processor interface {
	Process(context.Context, []byte, string) (domain.Derivatives, error)
}

type Photo struct {
	Source, Processed, Preview, MIME string
	Size                             int64
}

func (j Photo) Derive(ctx context.Context, store ObjectStore, processor Processor) error {
	source, err := store.Read(ctx, j.Source, j.Size)
	if err != nil {
		return err
	}
	if int64(len(source)) != j.Size {
		return domain.ErrInvalidImage
	}
	output, err := processor.Process(ctx, source, j.MIME)
	if err != nil {
		return err
	}
	if !output.Valid() {
		return domain.ErrInvalidImage
	}
	if err = store.PutImmutable(ctx, j.Processed, output.ContentType, output.Processed); err != nil {
		return err
	}
	return store.PutImmutable(ctx, j.Preview, output.ContentType, output.Preview)
}
