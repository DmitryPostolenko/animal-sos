package media

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/infrastructure/imageproc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/infrastructure/object"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/transport/http"
)

type LocalStore = object.LocalStore
type ObjectStore = contract.ObjectStore
type Processor = application.Processor
type Derivatives = domain.Derivatives

func NewLocalStore(root, base string, key [32]byte) (*LocalStore, error) {
	return object.NewLocalStore(root, base, key)
}

func NewR2Store(endpoint, bucket, access, secret string) (contract.ObjectStore, error) {
	return object.NewR2Store(endpoint, bucket, access, secret)
}

func NewVipsProcessor() Processor { return imageproc.NewVipsProcessor() }

func Gateway(store *LocalStore) transport.Gateway { return transport.Gateway{Local: store.Gateway()} }
